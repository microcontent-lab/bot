package ai

// Озвучка Silero на фейковом HTTP-сайдкаре: байты приезжают, лежащий сайдкар —
// повторяемая ошибка, брак фразы — неповторяемая.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/microcontent-lab/bot/internal/domain"
)

// fakeSidecar — маленький сайдкар озвучки: слушает фразу и отвечает заготовкой.
func fakeSidecar(t *testing.T, status int, body []byte, texts *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/say" {
			http.Error(w, "нет такой страницы", http.StatusNotFound)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "не могу прочитать запрос", http.StatusBadRequest)
			return
		}
		var req sayRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			http.Error(w, "тело запроса — не JSON", http.StatusBadRequest)
			return
		}
		if texts != nil {
			*texts = append(*texts, req.Text)
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newSilero — озвучка на коротком таймауте: тесту нечего ждать долго.
func newSilero(url string) *Silero {
	return NewSilero(url, &http.Client{Timeout: 2 * time.Second})
}

// TestSileroSpeak: фраза уезжает сайдкару, WAV-байты возвращаются.
func TestSileroSpeak(t *testing.T) {
	wav := []byte("RIFF-заготовка-аудио")
	var texts []string
	srv := fakeSidecar(t, http.StatusOK, wav, &texts)

	got, err := newSilero(srv.URL).Speak(context.Background(), "Всё началось с льда.")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if string(got) != string(wav) {
		t.Fatalf("приехали другие байты: %q", got)
	}
	if len(texts) != 1 || texts[0] != "Всё началось с льда." {
		t.Fatalf("сайдкару ушла не та фраза: %q", texts)
	}
}

// TestSileroSidecarDown: сайдкар лежит — UpstreamError, очередь повторит попытку.
func TestSileroSidecarDown(t *testing.T) {
	srv := fakeSidecar(t, http.StatusOK, []byte("RIFF"), nil)
	srv.Close() // сайдкар выключили

	_, err := newSilero(srv.URL).Speak(context.Background(), "фраза")
	var up *domain.UpstreamError
	if !errors.As(err, &up) {
		t.Fatalf("ждали UpstreamError, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("лежащий сайдкар должен быть retryable")
	}
}

// TestSileroSidecarBusy: сайдкар ответил 500 — повторяемая ошибка.
func TestSileroSidecarBusy(t *testing.T) {
	srv := fakeSidecar(t, http.StatusInternalServerError, []byte("ой"), nil)

	_, err := newSilero(srv.URL).Speak(context.Background(), "фраза")
	if !domain.IsRetryable(err) {
		t.Fatalf("сбой сайдкара должен быть retryable, получили: %v", err)
	}
}

// TestSileroBadPhrase: сайдкар отверг фразу — неповторяемая ошибка.
func TestSileroBadPhrase(t *testing.T) {
	srv := fakeSidecar(t, http.StatusBadRequest, []byte("плохая фраза"), nil)

	_, err := newSilero(srv.URL).Speak(context.Background(), "фраза")
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку, получили: %v", err)
	}
}

// TestSileroEmptyText: пустая фраза не уезжает сайдкару вовсе — плохие данные.
func TestSileroEmptyText(t *testing.T) {
	var texts []string
	srv := fakeSidecar(t, http.StatusOK, []byte("RIFF"), &texts)

	if _, err := newSilero(srv.URL).Speak(context.Background(), "   "); err == nil {
		t.Fatal("пустая фраза должна падать")
	} else if domain.IsRetryable(err) {
		t.Fatal("пустая фраза — не повторяем")
	}
	if len(texts) != 0 {
		t.Fatal("сайдкара не должны были звать")
	}
}

// TestSileroEmptyAudio: сайдкар вернул пустой файл — повторяемая ошибка (ErrEmptyAIResult).
func TestSileroEmptyAudio(t *testing.T) {
	srv := fakeSidecar(t, http.StatusOK, nil, nil)

	_, err := newSilero(srv.URL).Speak(context.Background(), "фраза")
	if !errors.Is(err, domain.ErrEmptyAIResult) {
		t.Fatalf("ждали ErrEmptyAIResult, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("пустой ответ должен быть retryable")
	}
}
