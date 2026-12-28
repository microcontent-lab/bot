package ai

// СЛОЙ: adapter. ЗАДАЧА: шаг 14 (feat/voice).
// ОТВЕТСТВЕННОСТЬ: SpeechSynthesizer Silero — локальный сайдкар озвучки (scripts/voice/serve.py).
// РЕАЛИЗУЕТ ПОРТ: SpeechSynthesizer (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: bytes, context, encoding/json, fmt, io, net/http, strings, internal/domain.
// НЕЛЬЗЯ: импортировать usecase; знать про MinIO — байты наверх сложит usecase.
// ГОТОВО, КОГДА: по фразе получаем WAV-байты; лежащий сайдкар — повторяемая ошибка,
// брак фразы — неповторяемая.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/microcontent-lab/bot/internal/domain"
)

// sileroMaxBody — предел ответа сайдкара: WAV одной фразы весит сотни килобайт.
// Без предела злой ответ заполнил бы память.
const sileroMaxBody = 32 << 20

// Silero — озвучка через локальный сайдкар Silero.
type Silero struct {
	url    string
	client *http.Client
}

// NewSilero собирает озвучку: url — адрес сайдкара, например http://127.0.0.1:634.
func NewSilero(url string, client *http.Client) *Silero {
	return &Silero{url: strings.TrimRight(strings.TrimSpace(url), "/"), client: client}
}

// sayRequest — тело запроса к сайдкару.
type sayRequest struct {
	Text string `json:"text"`
}

// Speak возвращает WAV-байты озвучки фразы. Пустая фраза — плохие данные;
// лежащий сайдкар — повторяемая ошибка (UpstreamError): очередь придёт снова.
func (s *Silero) Speak(ctx context.Context, text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, domain.NewValidation("пустая фраза для озвучки", nil)
	}
	payload, err := json.Marshal(sayRequest{Text: text})
	if err != nil {
		return nil, fmt.Errorf("не могу собрать запрос к озвучке: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+"/say", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("не могу собрать запрос к озвучке: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "audio/wav")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, domain.NewUpstream("silero", fmt.Errorf("не могу вызвать озвучку: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, sileroMaxBody))
	if err != nil {
		return nil, domain.NewUpstream("silero", fmt.Errorf("не могу прочитать ответ озвучки: %w", err))
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return nil, domain.NewUpstream("silero", fmt.Errorf("сайдкар озвучки ответил HTTP %d", resp.StatusCode))
	default:
		return nil, domain.NewValidation(
			fmt.Sprintf("сайдкар озвучки отклонил запрос: HTTP %d: %.200s", resp.StatusCode, body), nil)
	}
	if len(body) == 0 {
		return nil, domain.NewValidation("сайдкар озвучки вернул пустой файл", domain.ErrEmptyAIResult)
	}
	return body, nil
}
