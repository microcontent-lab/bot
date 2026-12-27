package telegram

// Бот без сети: Bot API подменяется локальным сервером. Проверяем вызовы API, повторы и остановку.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/microcontent-lab/bot/internal/domain"
)

// fakeAPI поднимает локальный Bot API: n — порядковый номер запроса, чтобы менять ответы.
func fakeAPI(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, n int)) *Bot {
	t.Helper()
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		n++
		cur := n
		mu.Unlock()
		handle(w, r, cur)
	}))
	t.Cleanup(srv.Close)
	return &Bot{api: srv.Client(), base: srv.URL + "/botTEST", log: zap.NewNop(), retry: time.Millisecond}
}

// apiOK пишет успешный ответ Bot API с результатом result.
func apiOK(w http.ResponseWriter, result string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true,"result":`+result+`}`)
}

// TestSendMessage: запрос уходит на метод sendMessage с ID диалога и текстом.
func TestSendMessage(t *testing.T) {
	var gotPath, gotChat, gotText string
	bot := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		gotPath, gotChat, gotText = r.URL.Path, r.PostForm.Get("chat_id"), r.PostForm.Get("text")
		apiOK(w, `{"message_id":1}`)
	})

	if err := bot.SendMessage(context.Background(), 7, "привет"); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if gotPath != "/botTEST/sendMessage" || gotChat != "7" || gotText != "привет" {
		t.Fatalf("запрос ушёл не так: путь %q, chat_id %q, text %q", gotPath, gotChat, gotText)
	}
}

// TestAPIError: Bot API ответил ошибкой — она с его пояснением и её можно повторить.
func TestAPIError(t *testing.T) {
	bot := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
	})

	err := bot.SendMessage(context.Background(), 7, "привет")
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("ждал ошибку с пояснением Bot API, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("ошибка Bot API должна быть retryable")
	}
}

// TestCallHidesToken: в ошибке при недоступном Bot API нет адреса запроса — в нём токен бота.
func TestCallHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close() // адрес остаётся, соединение уже не принимает
	bot := &Bot{api: srv.Client(), base: srv.URL + "/botSECRET-TOKEN", log: zap.NewNop()}

	err := bot.SendMessage(context.Background(), 7, "привет")
	if err == nil {
		t.Fatal("закрытый сервер должен давать ошибку")
	}
	if strings.Contains(err.Error(), "SECRET-TOKEN") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("ошибка выдаёт адрес запроса с токеном: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("недоступный Bot API — retryable")
	}
}

// TestRunDeliversAndStops: событие доходит до маршрутизатора; следующий опрос подтверждает
// получение; остановка по контексту проходит без ошибки.
func TestRunDeliversAndStops(t *testing.T) {
	const update = `{"update_id":41,"message":{"message_id":1,"from":{"id":7,"first_name":"Николай"},` +
		`"chat":{"id":7},"text":"привет"}}`
	var (
		mu      sync.Mutex
		offsets []string
		got     = make(chan Update, 1)
		second  = make(chan struct{})
	)
	bot := fakeAPI(t, func(w http.ResponseWriter, r *http.Request, n int) {
		switch n {
		case 1:
			apiOK(w, `[`+update+`]`)
		case 2:
			mu.Lock()
			offsets = append(offsets, r.PostForm.Get("offset"))
			mu.Unlock()
			close(second)
			<-r.Context().Done() // держим длинный запрос, пока клиент не отменит
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- bot.Run(ctx, func(_ context.Context, u Update) {
			select {
			case got <- u:
			default:
			}
		})
	}()

	select {
	case u := <-got:
		if u.UpdateID != 41 || u.Message == nil || u.Message.From.ID != 7 || u.Message.Text != "привет" {
			t.Fatalf("маршрутизатор получил не то: %+v", u)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("событие не дошло до маршрутизатора")
	}
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		t.Fatal("второго опроса не было")
	}
	mu.Lock()
	offset := offsets[0]
	mu.Unlock()
	if offset != "42" {
		t.Fatalf("второй опрос пришёл с offset=%s, ждали 42 — подтверждение полученного события", offset)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("после остановки ждали nil, получили: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("бот не остановился после отмены контекста")
	}
}

// TestRunRetries: временный сбой Bot API не останавливает бот — после паузы он спрашивает снова.
func TestRunRetries(t *testing.T) {
	got := make(chan Update, 1)
	bot := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request, n int) {
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		apiOK(w, `[{"update_id":1,"message":{"message_id":1,"from":{"id":7},"chat":{"id":7},"text":"привет"}}]`)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = bot.Run(ctx, func(_ context.Context, u Update) {
			select {
			case got <- u:
			default:
			}
		})
	}()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("после сбоя бот не повторил опрос")
	}
}

// TestRunBadToken: неверный токен — неисправимая ошибка, Run останавливается и возвращает её.
func TestRunBadToken(t *testing.T) {
	bot := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
	})

	err := bot.Run(context.Background(), func(context.Context, Update) {})
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку токена, получили: %v", err)
	}
}
