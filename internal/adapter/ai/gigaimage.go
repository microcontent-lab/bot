package ai

// СЛОЙ: adapter. ЗАДАЧА: виток «красота» — фон ролика рисует GigaChat (text2image).
// ОТВЕТСТВЕННОСТЬ: CoverGenerator — картинка-фон по текстовому заданию.
// РЕАЛИЗУЕТ ПОРТ: CoverGenerator (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: bytes, context, crypto/sha1, encoding/hex, encoding/json, fmt, io, net/http, regexp, strings, internal/domain.
// НЕЛЬЗЯ: импортировать usecase; печатать ключ и токены в ошибки.
// ГОТОВО, КОГДА: по заданию картинка лежит на складе; отказ тематики — неповторяемый,
// модель не вызвала рисование — повторяемый (спросим ещё раз).

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/microcontent-lab/bot/internal/domain"
)

const (
	// maxImage — предел файла картинки; без предела злой ответ заполнил бы память.
	maxImage = 32 << 20
)

// imgTag — тег картинки в ответе GigaChat: <img src="uuid" fuse="true"/>.
var imgTag = regexp.MustCompile(`<img[^>]*src="([0-9a-fA-F-]+)"`)

// FilePutter — куда рисовалка кладёт готовую картинку; склад MinIO подходит.
// Объявлен здесь, чтобы адаптер не импортировал usecase.
type FilePutter interface {
	// Put кладёт файл под ключом key.
	Put(ctx context.Context, key string, data []byte, contentType string) error
}

// GigaImage — рисовалка через встроенную функцию text2image GigaChat.
// Токен берём на каждую картинку: картинки редкие (одна на карточку), кеш не нужен.
type GigaImage struct {
	client   *http.Client
	key      string // авторизационные данные из личного кабинета; в ошибках не светим
	scope    string
	oauthURL string
	chatURL  string
	filesURL string
	put      FilePutter
}

// NewGigaImage собирает рисовалку: key и scope — те же, что у сценариста.
func NewGigaImage(key, scope string, client *http.Client, put FilePutter) *GigaImage {
	return &GigaImage{
		client:   client,
		key:      strings.TrimSpace(key),
		scope:    strings.TrimSpace(scope),
		oauthURL: "https://ngw.devices.sberbank.ru:9443/api/v2/oauth",
		// Старый адрес закрыт 25.12.2026; новый единый — api.giga.chat.
		chatURL:  "https://api.giga.chat/v1/chat/completions",
		filesURL: "https://api.giga.chat/v1/files",
		put:      put,
	}
}

// Cover рисует картинку по заданию и кладёт её на склад; возвращает адрес.
func (g *GigaImage) Cover(ctx context.Context, prompt domain.ImagePrompt) (domain.Image, error) {
	task := strings.TrimSpace(prompt.Text)
	if task == "" {
		return domain.Image{}, domain.NewValidation("пустое задание для рисовалки", nil)
	}
	token, err := g.token(ctx)
	if err != nil {
		return domain.Image{}, err
	}

	content, finish, err := g.chat(ctx, token, task)
	if err != nil {
		return domain.Image{}, err
	}
	if strings.Contains(finish, "blacklist") {
		// Тематический фильтр Сбера: повтор тот же запрос не изменит ответ.
		return domain.Image{}, domain.NewValidation(
			"GigaChat отклонил задание по темам (blacklist): %.160s", nil)
	}
	m := imgTag.FindStringSubmatch(content)
	if m == nil {
		// Модель передумала звать рисование — попросим ещё раз на повторе задачи.
		return domain.Image{}, domain.NewValidation(
			fmt.Sprintf("GigaChat не нарисовал картинку; ответ: %.160s", content), domain.ErrEmptyAIResult)
	}

	data, err := g.download(ctx, token, m[1])
	if err != nil {
		return domain.Image{}, err
	}
	key := "cover/" + promptHash(task) + ".jpg"
	if err := g.put.Put(ctx, key, data, "image/jpeg"); err != nil {
		return domain.Image{}, err
	}
	return domain.Image{BlobKey: key}, nil
}

// chat просит GigaChat нарисовать; возвращает текст ответа и причину его конца.
func (g *GigaImage) chat(ctx context.Context, token, task string) (content, finish string, err error) {
	payload, err := json.Marshal(chatRequest{
		Model:        scriptModel,
		FunctionCall: "auto",
		Messages: []chatMessage{
			{Role: "user", Content: "Нарисуй " + task},
		},
	})
	if err != nil {
		return "", "", fmt.Errorf("не могу собрать запрос к рисовалке: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.chatURL, bytes.NewReader(payload))
	if err != nil {
		return "", "", fmt.Errorf("не могу собрать запрос к рисовалке: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("RqUID", rqID())

	resp, err := g.client.Do(req)
	if err != nil {
		return "", "", domain.NewUpstream("gigachat", fmt.Errorf("не могу вызвать рисовалку: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", "", domain.NewUpstream("gigachat", fmt.Errorf("не могу прочитать ответ рисовалки: %w", err))
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusUnauthorized:
		return "", "", domain.NewValidation("GigaChat не принял авторизационный ключ (HTTP 401)", nil)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return "", "", domain.NewUpstream("gigachat", fmt.Errorf("рисовалка GigaChat ответила HTTP %d", resp.StatusCode))
	default:
		return "", "", domain.NewValidation(
			fmt.Sprintf("GigaChat отклонил запрос: HTTP %d: %.200s", resp.StatusCode, body), nil)
	}

	var parsed struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", domain.NewUpstream("gigachat", fmt.Errorf("ответ рисовалки не разбирается как JSON: %w", err))
	}
	if len(parsed.Choices) == 0 {
		return "", "", domain.NewValidation("у ответа рисовалки нет вариантов", domain.ErrEmptyAIResult)
	}
	return parsed.Choices[0].Message.Content, parsed.Choices[0].FinishReason, nil
}

// download тянет нарисованную картинку по её идентификатору.
func (g *GigaImage) download(ctx context.Context, token, fileID string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.filesURL+"/"+fileID+"/content", nil)
	if err != nil {
		return nil, fmt.Errorf("не могу собрать запрос картинки: %w", err)
	}
	req.Header.Set("Accept", "application/jpg")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("RqUID", rqID())

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, domain.NewUpstream("gigachat", fmt.Errorf("не могу скачать картинку: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImage))
	if err != nil {
		return nil, domain.NewUpstream("gigachat", fmt.Errorf("не могу прочитать картинку: %w", err))
	}
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return nil, domain.NewUpstream("gigachat", fmt.Errorf("картинка: GigaChat ответил HTTP %d", resp.StatusCode))
	default:
		return nil, domain.NewValidation(
			fmt.Sprintf("картинка не отдаётся: HTTP %d: %.200s", resp.StatusCode, data), nil)
	}
	if len(data) == 0 {
		return nil, domain.NewValidation("GigaChat вернул пустой файл картинки", domain.ErrEmptyAIResult)
	}
	return data, nil
}

// token получает токен доступа у Сбера; ключ и область — те же, что у сценариста.
func (g *GigaImage) token(ctx context.Context) (string, error) {
	form := "grant_type=client_credentials"
	if g.scope != "" {
		form += "&scope=" + g.scope
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.oauthURL, strings.NewReader(form))
	if err != nil {
		return "", fmt.Errorf("не могу собрать запрос токена GigaChat: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("RqUID", rqID())
	req.Header.Set("Authorization", "Basic "+g.key)

	resp, err := g.client.Do(req)
	if err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("не могу получить токен GigaChat: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("не могу прочитать ответ о токене: %w", err))
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusUnauthorized:
		return "", domain.NewValidation(
			"GigaChat не принял авторизационный ключ — проверь GIGACHAT_KEY и GIGACHAT_SCOPE (HTTP 401)", nil)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return "", domain.NewUpstream("gigachat", fmt.Errorf("запрос токена: GigaChat ответил HTTP %d", resp.StatusCode))
	default:
		return "", domain.NewValidation(
			fmt.Sprintf("запрос токена отклонён: HTTP %d: %.200s", resp.StatusCode, body), nil)
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("ответ о токене не разбирается как JSON: %w", err))
	}
	if parsed.AccessToken == "" {
		return "", domain.NewValidation("в ответе GigaChat нет токена доступа", domain.ErrEmptyAIResult)
	}
	return parsed.AccessToken, nil
}

// promptHash — часть адреса картинки на складе: одно задание — один адрес,
// повтор задачи не плодит дубликаты.
func promptHash(task string) string {
	sum := sha1.Sum([]byte(task))
	return hex.EncodeToString(sum[:8])
}
