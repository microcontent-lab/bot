package ai

// Сценарист GigaChat без сети: серверы Сбера (токен и чат) подменены локальными.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microcontent-lab/bot/internal/domain"
)

// scenesJSON — ответ ИИ с n валидными сценами; wrap — оборачивать ли в markdown-блок.
func scenesJSON(n int, wrap bool) string {
	s := `{"scenes":[`
	for i := 1; i <= n; i++ {
		if i > 1 {
			s += ","
		}
		s += fmt.Sprintf(`{"no":%d,"text":"фраза %d","keyword":"слово %d"}`, i, i, i)
	}
	s += `]}`
	if wrap {
		return "```json\n" + s + "\n```"
	}
	return s
}

// chatAnswer — конверт ответа GigaChat с одним вариантом.
func chatAnswer(content string) string {
	body, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
	})
	return string(body)
}

// gigaOn поднимает сценарист поверх локальных серверов вместо серверов Сбера.
// oauth и chat — счетчики вызовов; chatErr — ошибка для первого чат-запроса (nil — без ошибки).
func gigaOn(t *testing.T, oauth func(w http.ResponseWriter) bool, chat func(w http.ResponseWriter, n int) bool) *GigaChat {
	t.Helper()
	var oauthCalls, chatCalls atomic.Int32
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = oauthCalls.Add(1)
		if !oauth(w) {
			return
		}
	}))
	t.Cleanup(oauthSrv.Close)
	chatSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !chat(w, int(chatCalls.Add(1))) {
			return
		}
	}))
	t.Cleanup(chatSrv.Close)

	g := NewGigaChat("тестовый-ключ", DefaultScope, oauthSrv.Client())
	g.oauthURL, g.chatURL = oauthSrv.URL+"/oauth", chatSrv.URL+"/chat"
	return g
}

// oauthOK — успешный ответ о токене.
func oauthOK(w http.ResponseWriter) bool {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"access_token":"токен-1","expires_at":` +
		fmt.Sprint(time.Now().Add(time.Hour).UnixMilli()) + `}`))
	return true
}

// chatOK — успешный ответ чата.
func chatOK(w http.ResponseWriter, content string) bool {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(chatAnswer(content)))
	return true
}

// article — статья для запросов.
func article() domain.Article {
	return domain.Article{SourceURL: "https://habr.com/ru/articles/1/", Title: "Заголовок", Body: "Текст", License: "author", Language: "ru"}
}

// TestWriteHappy: статья превращается в сценарий из 6 сцен; JSON в markdown-блоке тоже читается.
func TestWriteHappy(t *testing.T) {
	g := gigaOn(t, oauthOK, func(w http.ResponseWriter, _ int) bool {
		return chatOK(w, scenesJSON(7, true))
	})

	script, err := g.Write(context.Background(), article())
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if len(script.Scenes) != 7 {
		t.Fatalf("сцен %d, ждали 7", len(script.Scenes))
	}
	if script.Scenes[0].No != 1 || script.Scenes[0].Text != "фраза 1" || script.Scenes[0].Keyword != "слово 1" {
		t.Fatalf("первая сцена не та: %+v", script.Scenes[0])
	}
}

// TestWriteTokenCached: два сценария — один запрос токена: токен живёт в кэше.
func TestWriteTokenCached(t *testing.T) {
	var oauthCalls atomic.Int32
	g := gigaOn(t, func(w http.ResponseWriter) bool {
		_ = oauthCalls.Add(1)
		return oauthOK(w)
	}, func(w http.ResponseWriter, _ int) bool {
		return chatOK(w, scenesJSON(6, false))
	})

	for i := 0; i < 2; i++ {
		if _, err := g.Write(context.Background(), article()); err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
	}
	if n := oauthCalls.Load(); n != 1 {
		t.Fatalf("за токеном ходили %d раз, ждали 1 — токен должен жить в кэше", n)
	}
}

// TestWriteEmpty: ИИ ответил пустотой — ErrEmptyAIResult, и он повторяемый.
func TestWriteEmpty(t *testing.T) {
	g := gigaOn(t, oauthOK, func(w http.ResponseWriter, _ int) bool {
		return chatOK(w, "   ")
	})

	_, err := g.Write(context.Background(), article())
	if !errors.Is(err, domain.ErrEmptyAIResult) {
		t.Fatalf("ждали ErrEmptyAIResult, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("пустой ответ ИИ повторяем")
	}
}

// TestWriteBroken: брак от ИИ — не JSON, пустые сцены, слишком мало или слишком много сцен.
func TestWriteBroken(t *testing.T) {
	cases := map[string]string{
		"не JSON":         "просто текст без сценариев",
		"пустые сцены":    `{"scenes":[]}`,
		"слишком мало":    scenesJSON(5, false),
		"слишком много":   scenesJSON(11, false),
		"сцены не полные": `{"scenes":[{"no":1,"text":"а","keyword":""},{"no":2,"text":"б","keyword":"б"}]}`,
		"нумерация битая": `{"scenes":[{"no":2,"text":"а","keyword":"а"}]}`,
	}
	for name, answer := range cases {
		t.Run(name, func(t *testing.T) {
			g := gigaOn(t, oauthOK, func(w http.ResponseWriter, _ int) bool {
				return chatOK(w, answer)
			})
			_, err := g.Write(context.Background(), article())
			var ve *domain.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("ждал плохие данные, получили: %v", err)
			}
			if !domain.IsRetryable(err) {
				t.Fatal("брак ИИ повторяем — домен это знает")
			}
		})
	}
}

// TestWriteServerDown: 500 и 429 от GigaChat — сбой сервиса, повторяем; 401 обновляет токен и чат проходит со второй попытки.
func TestWriteServerCodes(t *testing.T) {
	t.Run("сбой сервиса", func(t *testing.T) {
		for _, code := range []int{500, 429} {
			g := gigaOn(t, oauthOK, func(w http.ResponseWriter, _ int) bool {
				w.WriteHeader(code)
				return true
			})
			_, err := g.Write(context.Background(), article())
			if !domain.IsRetryable(err) {
				t.Fatalf("HTTP %d: ждал retryable, получили: %v", code, err)
			}
		}
	})
	t.Run("токен протух — обновили и прошли", func(t *testing.T) {
		g := gigaOn(t, oauthOK, func(w http.ResponseWriter, n int) bool {
			if n == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return true
			}
			return chatOK(w, scenesJSON(6, false))
		})
		script, err := g.Write(context.Background(), article())
		if err != nil || len(script.Scenes) != 6 {
			t.Fatalf("после обновления токена сценарий не написан: %v", err)
		}
	})
	t.Run("ключ не принят — не повторяем", func(t *testing.T) {
		g := gigaOn(t, func(w http.ResponseWriter) bool {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}, func(w http.ResponseWriter, _ int) bool {
			t.Error("с битым ключом чат не должен был зваться")
			return true
		})
		_, err := g.Write(context.Background(), article())
		var ve *domain.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("ждал плохие данные про ключ, получили: %v", err)
		}
		if domain.IsRetryable(err) {
			t.Fatal("битый ключ повторять бессмысленно")
		}
	})
}

// TestNoURLSecrets: сетевые ошибки не содержат ни ключа, ни токена.
func TestNoURLSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close() // адрес остаётся, соединение уже не принимает
	g := &GigaChat{client: srv.Client(), key: "СЕКРЕТ-КЛЮЧ", oauthURL: srv.URL + "/oauth", chatURL: srv.URL + "/chat"}

	_, err := g.Write(context.Background(), article())
	if err == nil {
		t.Fatal("закрытый сервер должен давать ошибку")
	}
	if errors.Is(err, err) && (contains(err.Error(), "СЕКРЕТ") || contains(err.Error(), "Bearer")) {
		t.Fatalf("ошибка выдаёт секрет: %v", err)
	}
}

// contains — короткая обёртка ради читаемости проверки.
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
