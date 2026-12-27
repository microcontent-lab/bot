package telegram

// СЛОЙ: delivery (вход/выход). ЗАДАЧА: шаг 11 (feat/ingest).
// ОТВЕТСТВЕННОСТЬ: клиент Bot API, прокси, long polling, graceful shutdown.
// МОЖНО ИМПОРТИРОВАТЬ: context, encoding/json, fmt, io, net/http, net/url, strconv, strings, time, zap,
// internal/domain, internal/pkg/httpx.
// НЕЛЬЗЯ: содержать бизнес-логику — только транспорт до usecase.
// ГОТОВО, КОГДА: бот ходит через прокси и корректно останавливается по контексту.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/microcontent-lab/bot/internal/domain"
	"github.com/microcontent-lab/bot/internal/pkg/httpx"
)

const (
	// apiBase — адрес Bot API; к нему добавляется токен бота.
	apiBase = "https://api.telegram.org/bot"
	// pollTimeout — сколько Bot API держит запрос getUpdates, прежде чем ответить пустым списком.
	pollTimeout = 30 * time.Second
	// httpTimeout — больше pollTimeout, иначе клиент обрывал бы длинный запрос раньше времени.
	httpTimeout = 45 * time.Second
	// retryFirst, retryMax — пауза после сбоя Bot API растёт от первой до максимальной.
	retryFirst = time.Second
	retryMax   = 30 * time.Second
)

// Update — одно событие от Bot API: сообщение, клик по кнопке и т.п.
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
}

// Message — сообщение, присланное боту.
type Message struct {
	MessageID int64  `json:"message_id"`
	From      *User  `json:"from"`
	Chat      *Chat  `json:"chat"`
	Text      string `json:"text"`
}

// User — автор сообщения.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

// Chat — диалог, куда отвечать.
type Chat struct {
	ID int64 `json:"id"`
}

// Bot — админ-бот: опрашивает Bot API и отдаёт события маршрутизатору.
type Bot struct {
	api   *http.Client
	base  string // адрес вида https://api.telegram.org/bot<токен>
	log   *zap.Logger
	retry time.Duration // пауза после сбоя; удваивается до retryMax
}

// NewBot собирает бота: token — от BotFather; proxyURL пустой — напрямую, иначе через прокси.
func NewBot(token, proxyURL string, log *zap.Logger) (*Bot, error) {
	if log == nil {
		log = zap.NewNop()
	}
	client, err := httpx.NewClient(proxyURL, httpTimeout)
	if err != nil {
		return nil, fmt.Errorf("не могу настроить подключение к Telegram: %w", err)
	}
	return &Bot{api: client, base: apiBase + token, log: log, retry: retryFirst}, nil
}

// Run опрашивает Bot API, пока не отменят ctx, и отдаёт каждое событие в route.
// После остановки возвращает nil; неисправимую ошибку (например, неверный токен) возвращает сразу.
func (b *Bot) Run(ctx context.Context, route func(ctx context.Context, u Update)) error {
	var offset int64
	pause := b.retry
	for {
		updates, err := b.getUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return nil // нас остановили — это не сбой
			}
			if !domain.IsRetryable(err) {
				return err
			}
			b.log.Warn("Bot API не отвечает — повторю", zap.Error(err), zap.Duration("пауза", pause))
			if !wait(ctx, pause) {
				return nil
			}
			pause = min(pause*2, retryMax)
			continue
		}
		pause = b.retry
		if len(updates) == 0 {
			continue // за время ожидания событий не было
		}
		for _, u := range updates {
			route(ctx, u)
		}
		// Подтверждаем получение после обработки: если бот упадёт посреди раздачи, события придут заново.
		// Дубль безопасен — карточка по ссылке заводится один раз.
		offset = updates[len(updates)-1].UpdateID + 1
	}
}

// getUpdates спрашивает у Bot API события, начиная с offset.
func (b *Bot) getUpdates(ctx context.Context, offset int64) ([]Update, error) {
	params := url.Values{
		"offset":  {strconv.FormatInt(offset, 10)},
		"timeout": {strconv.Itoa(int(pollTimeout / time.Second))},
	}
	var updates []Update
	if err := b.call(ctx, "getUpdates", params, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

// SendMessage отправляет текстовое сообщение в диалог chatID.
func (b *Bot) SendMessage(ctx context.Context, chatID int64, text string) error {
	params := url.Values{
		"chat_id": {strconv.FormatInt(chatID, 10)},
		"text":    {text},
	}
	return b.call(ctx, "sendMessage", params, nil)
}

// response — конверт Bot API: ok всегда, при успехе ещё result, при ошибке — описание.
type response struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Result      json.RawMessage `json:"result"`
}

// call делает POST-запрос к методу Bot API и раскладывает result в dst (nil — результат не нужен).
// Сетевые сбои и ответы Bot API об ошибках — UpstreamError: их можно повторить.
func (b *Bot) call(ctx context.Context, method string, params url.Values, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		b.base+"/"+method, strings.NewReader(params.Encode()))
	if err != nil {
		return fmt.Errorf("не могу собрать запрос %s: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := b.api.Do(req)
	if err != nil {
		// В сетевой ошибке есть адрес запроса, а в нём — токен бота: в логи он попасть не должен.
		return domain.NewUpstream("telegram", fmt.Errorf("не могу вызвать %s: %w", method, noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.NewUpstream("telegram", fmt.Errorf("не могу прочитать ответ %s: %w", method, err))
	}

	var env response
	if err := json.Unmarshal(body, &env); err != nil {
		return domain.NewUpstream("telegram",
			fmt.Errorf("%s ответил не JSON (статус %d): %.200s", method, resp.StatusCode, body))
	}
	if !env.OK {
		if env.ErrorCode == http.StatusUnauthorized {
			// Неверный токен повторами не лечится — останавливаемся и объясняем.
			return fmt.Errorf("токен бота не принят Telegram: %s", env.Description)
		}
		return domain.NewUpstream("telegram", fmt.Errorf("%s: %s", method, env.Description))
	}
	if dst != nil {
		if err := json.Unmarshal(env.Result, dst); err != nil {
			return domain.NewUpstream("telegram", fmt.Errorf("не могу разобрать ответ %s: %w", method, err))
		}
	}
	return nil
}

// noURL снимает с сетевой ошибки адрес запроса — оставляет только её причину.
func noURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// wait ждёт d или отмену ctx; false — контекст отменён, ждать больше нечего.
func wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
