package ai

// СЛОЙ: adapter. ЗАДАЧА: шаг 13 (feat/ai-script).
// ОТВЕТСТВЕННОСТЬ: сценарист GigaChat — переписывает статью в истории из сцен по порту ScriptWriter.
// РЕАЛИЗУЕТ ПОРТ: ScriptWriter (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: bytes, context, crypto/rand, encoding/hex, encoding/json, errors, fmt, io, net/http, net/url, strings, sync, time, internal/domain.
// НЕЛЬЗЯ: импортировать usecase; печатать ключ и токены в ошибки.
// ГОТОВО, КОГДА: реальный вызов даёт Script; пустой ответ → domain.ErrEmptyAIResult, брак → ErrBadScript.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/microcontent-lab/bot/internal/domain"
)

const (
	// scriptPrompt — задание сценаристу: правила истории и формат ответа.
	scriptPrompt = `Ты — сценарист коротких вертикальных роликов. Перепиши статью в историю-рассказ.

Правила:
- Ровно от 6 до 10 сцен. Каждая сцена — одна короткая фраза для озвучки (до 15 слов)
  и одно ключевое слово для крупного текста на экране (до 3 слов).
- Пиши по-русски, просто и живо. Без вступлений вида «в этой статье» — сразу к сути.
- Пересказывай только фактами статьи, ничего не выдумывай и не добавляй от себя.
- Ключевое слово — суть сцены одним-двумя словами, без кавычек и точек.

Ответь только JSON без пояснений и без markdown:
{"scenes":[{"no":1,"text":"фраза для озвучки","keyword":"ключевое слово"}]}`

	// scriptModel — модель GigaChat для текста. Старое имя «GigaChat» закрыто вместе
	// со старым адресом 25.12.2026; новое поколение живёт на api.giga.chat.
	scriptModel = "GigaChat-2"
	// DefaultScope — область доступа по умолчанию: личный кабинет Сбера.
	DefaultScope = "GIGACHAT_API_PERS"
	// maxArticleRunes — сколько символов статьи уходит в запрос. Истории нужна суть,
	// а не весь текст: короче запрос — надёжнее и дешевле ответ.
	maxArticleRunes = 6000
	// scriptMaxTokens — предел ответа: 6–10 сцен с запасом. Без предела длинная статья
	// приводила к обрезанному JSON, который не разбирался.
	scriptMaxTokens = 1000
	// maxBody — предел ответа ИИ; без предела злой ответ заполнил бы память.
	maxBody = 5 << 20
	// tokenReserve — запас до конца жизни токена; обновляем заранее.
	tokenReserve = time.Minute
)

// GigaChat — сценарист на API Сбера: держит токен доступа и пишет истории из сцен.
type GigaChat struct {
	client   *http.Client
	key      string // авторизационные данные из личного кабинета; в ошибках не светим
	scope    string
	oauthURL string
	chatURL  string

	mu          sync.Mutex
	accessToken string
	expiry      time.Time
}

// NewGigaChat собирает сценариста: key — авторизационные данные Сбера, scope пустой — личный кабинет.
func NewGigaChat(key, scope string, client *http.Client) *GigaChat {
	return &GigaChat{
		client:   client,
		key:      strings.TrimSpace(key),
		scope:    strings.TrimSpace(scope),
		oauthURL: "https://ngw.devices.sberbank.ru:9443/api/v2/oauth",
		// Старый адрес gigachat.devices.sberbank.ru закрыт 25.12.2026; новый единый — api.giga.chat.
		chatURL: "https://api.giga.chat/v1/chat/completions",
	}
}

// Write превращает статью в историю из сцен. Пустой ответ и брак от ИИ —
// ErrEmptyAIResult и ErrBadScript: обе ошибки повторяемые, домен их знает.
func (g *GigaChat) Write(ctx context.Context, article domain.Article) (domain.Script, error) {
	content, err := g.chat(ctx, articleText(article))
	if err != nil {
		return domain.Script{}, err
	}
	if strings.TrimSpace(content) == "" {
		return domain.Script{}, domain.NewValidation("GigaChat вернул пустой ответ", domain.ErrEmptyAIResult)
	}

	scenes, err := parseScript(content)
	if err != nil {
		return domain.Script{}, err
	}
	script, err := domain.NewScript(scenes)
	if err != nil {
		return domain.Script{}, err
	}
	if len(script.Scenes) < 6 || len(script.Scenes) > 10 {
		return domain.Script{}, domain.NewValidation(
			fmt.Sprintf("GigaChat вернул %d сцен, нужно 6–10", len(script.Scenes)), domain.ErrBadScript)
	}
	return script, nil
}

// articleText собирает текст запроса: название и текст статьи (длинные режем).
func articleText(a domain.Article) string {
	body := []rune(a.Body)
	if len(body) > maxArticleRunes {
		body = body[:maxArticleRunes]
	}
	return "Статья: " + a.Title + "\n\n" + string(body)
}

// chat делает запрос к GigaChat. Ответ 401 значит токен протух — обновляем и пробуем ещё раз.
func (g *GigaChat) chat(ctx context.Context, user string) (string, error) {
	for attempt := 0; ; attempt++ {
		token, err := g.token(ctx)
		if err != nil {
			return "", err
		}

		payload, err := json.Marshal(chatRequest{
			Model:     scriptModel,
			MaxTokens: scriptMaxTokens,
			Messages: []chatMessage{
				{Role: "system", Content: scriptPrompt},
				{Role: "user", Content: user},
			},
		})
		if err != nil {
			return "", fmt.Errorf("не могу собрать запрос к GigaChat: %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.chatURL, bytes.NewReader(payload))
		if err != nil {
			return "", fmt.Errorf("не могу собрать запрос к GigaChat: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("RqUID", rqID())

		content, err := doChat(g.client.Do(req))
		if err == nil {
			return content, nil
		}
		if attempt > 0 || !tokenRejected(err) {
			return "", err
		}
		g.dropToken() // токен протух — следующий круг возьмёт свежий
	}
}

// chatRequest — тело запроса к GigaChat.
type chatRequest struct {
	Model        string        `json:"model"`
	Messages     []chatMessage `json:"messages"`
	MaxTokens    int           `json:"max_tokens,omitempty"`
	FunctionCall string        `json:"function_call,omitempty"` // "auto" — пусть модель сама зовёт рисование
}

// chatMessage — одно сообщение диалога.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatResponse — ответ GigaChat; нужен первый вариант ответа.
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// doChat выполняет запрос к GigaChat и возвращает текст ответа.
func doChat(resp *http.Response, err error) (string, error) {
	if err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("не могу вызвать GigaChat: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("не могу прочитать ответ GigaChat: %w", err))
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusUnauthorized:
		return "", domain.NewValidation("GigaChat отклонил токен (HTTP 401)", nil)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return "", domain.NewUpstream("gigachat", fmt.Errorf("GigaChat ответил HTTP %d", resp.StatusCode))
	default:
		return "", domain.NewValidation(
			fmt.Sprintf("GigaChat отклонил запрос: HTTP %d: %.200s", resp.StatusCode, body), nil)
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("ответ GigaChat не разбирается как JSON: %w", err))
	}
	if len(parsed.Choices) == 0 {
		return "", domain.NewValidation("у ответа GigaChat нет вариантов", domain.ErrEmptyAIResult)
	}
	return parsed.Choices[0].Message.Content, nil
}

// scriptBody — сцены в ответе ИИ.
type scriptBody struct {
	Scenes []struct {
		No      int    `json:"no"`
		Text    string `json:"text"`
		Keyword string `json:"keyword"`
	} `json:"scenes"`
}

// parseScript вырезает JSON из ответа ИИ (любит оборачивать в ```блоки```) и собирает сцены.
func parseScript(content string) ([]domain.Scene, error) {
	start, end := strings.Index(content, "{"), strings.LastIndex(content, "}")
	if start < 0 || end <= start {
		// ИИ иногда отдаёт голый массив сцен без объекта — понимаем и его.
		arrStart, arrEnd := strings.Index(content, "["), strings.LastIndex(content, "]")
		if arrStart < 0 || arrEnd <= arrStart {
			return nil, domain.NewValidation("в ответе ИИ нет JSON со сценами", domain.ErrBadScript)
		}
		content = `{"scenes":` + content[arrStart:arrEnd+1] + `}`
		start, end = 0, len(content)-1
	}
	var body scriptBody
	if err := json.Unmarshal([]byte(content[start:end+1]), &body); err != nil {
		// Кусок ответа в ошибку: без него в логе не понять, что именно сломал ИИ.
		return nil, domain.NewValidation(
			fmt.Sprintf("JSON сцен не разбирается (%v); ответ ИИ: %.160s", err, content[start:end+1]),
			domain.ErrBadScript)
	}
	if len(body.Scenes) == 0 {
		return nil, domain.NewValidation("ИИ вернул сценарий без сцен", domain.ErrEmptyAIResult)
	}
	scenes := make([]domain.Scene, 0, len(body.Scenes))
	for _, s := range body.Scenes {
		scenes = append(scenes, domain.Scene{
			No:      s.No,
			Text:    strings.TrimSpace(s.Text),
			Keyword: strings.TrimSpace(s.Keyword),
		})
	}
	return scenes, nil
}

// token даёт действующий токен доступа; закончился — получает новый у Сбера.
func (g *GigaChat) token(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.accessToken != "" && time.Now().Before(g.expiry) {
		return g.accessToken, nil
	}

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
		// Ключ или область доступа не приняты — повторами не лечится, говорим, что проверить.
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
		ExpiresAt   int64  `json:"expires_at"` // миллисекунды от начала эпохи
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", domain.NewUpstream("gigachat", fmt.Errorf("ответ о токене не разбирается как JSON: %w", err))
	}
	if parsed.AccessToken == "" || parsed.ExpiresAt == 0 {
		return "", domain.NewValidation("в ответе GigaChat нет токена доступа", domain.ErrEmptyAIResult)
	}
	g.accessToken = parsed.AccessToken
	g.expiry = time.UnixMilli(parsed.ExpiresAt).Add(-tokenReserve)
	return g.accessToken, nil
}

// dropToken сбрасывает токен: следующий запрос возьмёт свежий.
func (g *GigaChat) dropToken() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.accessToken = ""
	g.expiry = time.Time{}
}

// tokenRejected отвечает, отклонил ли GigaChat токен (HTTP 401).
func tokenRejected(err error) bool {
	var ve *domain.ValidationError
	return errors.As(err, &ve) && strings.Contains(ve.What, "HTTP 401")
}

// rqID — случайный UUID для заголовка RqUID: его требует API Сбера.
func rqID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("rq-%d", time.Now().UnixNano())
	}
	s := hex.EncodeToString(b[:])
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

// noURL снимает с сетевой ошибки адрес запроса — оставляет только её причину.
func noURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
