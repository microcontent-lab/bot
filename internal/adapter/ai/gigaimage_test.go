package ai

// Рисовалка GigaChat на фейковых HTTP-серверах: картинка приезжает и кладётся на склад,
// отказ тематики не повторяем, заикание сервиса — повторяем.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
)

// fakePutter — склад в памяти для тестов рисовалки.
type fakePutter struct {
	files map[string][]byte
}

// Put запоминает файл.
func (f *fakePutter) Put(_ context.Context, key string, data []byte, _ string) error {
	if f.files == nil {
		f.files = map[string][]byte{}
	}
	f.files[key] = append([]byte(nil), data...)
	return nil
}

// imageServer — маленький GigaChat: токен, чат с картинкой, файл картинки.
// chatStatus задают тесты, чтобы проверить сбои; texts помнит задания.
type imageServer struct {
	srv        *httptest.Server
	chatStatus int
	chatBody   string // тело ответа чата целиком (заготовки тестов)
	texts      []string
	oauthCalls int
}

// newImageServer поднимает фейковый GigaChat с живым чатом.
func newImageServer(t *testing.T) *imageServer {
	t.Helper()
	s := &imageServer{chatStatus: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth", func(w http.ResponseWriter, r *http.Request) {
		s.oauthCalls++
		_, _ = fmt.Fprint(w, `{"access_token":"t-token"}`)
	})
	mux.HandleFunc("/chat", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req chatRequest
		_ = json.Unmarshal(raw, &req)
		s.texts = append(s.texts, req.Messages[0].Content)
		w.WriteHeader(s.chatStatus)
		_, _ = w.Write([]byte(s.chatBody))
	})
	mux.HandleFunc("/files/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "JPEG-байты-картинки")
	})
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

// newTestGigaImage собирает рисовалку на фейковый сервер.
func newTestGigaImage(s *imageServer, put *fakePutter) *GigaImage {
	g := NewGigaImage("ключ", "scope", s.srv.Client(), put)
	g.oauthURL = s.srv.URL + "/oauth"
	g.chatURL = s.srv.URL + "/chat"
	g.filesURL = s.srv.URL + "/files"
	return g
}

// happyChatBody — ответ чата с нарисованной картинкой.
func happyChatBody() string {
	return `{"choices":[{"finish_reason":"stop","message":{"content":"Держи: <img src=\"a1b2c3d4-e5f6-7890-abcd-ef1234567890\" fuse=\"true\"/>"}}]}`
}

// TestGigaImageCover: задание уезжает с «Нарисуй», картинка кладётся на склад;
// то же задание — тот же адрес.
func TestGigaImageCover(t *testing.T) {
	s := newImageServer(t)
	s.chatBody = happyChatBody()
	put := &fakePutter{}
	g := newTestGigaImage(s, put)

	img, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "тёмный звёздный фон, без текста"})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if !strings.HasPrefix(img.BlobKey, "cover/") || !strings.HasSuffix(img.BlobKey, ".jpg") {
		t.Fatalf("адрес картинки странный: %q", img.BlobKey)
	}
	data, ok := put.files[img.BlobKey]
	if !ok || string(data) != "JPEG-байты-картинки" {
		t.Fatalf("на складе не та картинка: %q", data)
	}
	if len(s.texts) != 1 || !strings.HasPrefix(s.texts[0], "Нарисуй ") {
		t.Fatalf("задание ушло без «Нарисуй»: %q", s.texts)
	}

	again, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "тёмный звёздный фон, без текста"})
	if err != nil || again.BlobKey != img.BlobKey {
		t.Fatalf("то же задание дало другой адрес: %q (был %q), ошибка %v", again.BlobKey, img.BlobKey, err)
	}
	if s.oauthCalls < 2 {
		t.Fatalf("токен берём на каждую картинку, взяли %d раз", s.oauthCalls)
	}
}

// TestGigaImageNoPicture: модель не позвала рисование — повторяемая ошибка.
func TestGigaImageNoPicture(t *testing.T) {
	s := newImageServer(t)
	s.chatBody = `{"choices":[{"finish_reason":"stop","message":{"content":"Не хочу рисовать."}}]}`
	g := newTestGigaImage(s, &fakePutter{})

	_, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "фон"})
	if !errors.Is(err, domain.ErrEmptyAIResult) {
		t.Fatalf("ждали ErrEmptyAIResult, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("отказ модели должен быть retryable — спросим ещё раз")
	}
}

// TestGigaImageBlacklist: тематический фильтр — неповторяемая ошибка.
func TestGigaImageBlacklist(t *testing.T) {
	s := newImageServer(t)
	s.chatBody = `{"choices":[{"finish_reason":"blacklist","message":{"content":"Нельзя."}}]}`
	g := newTestGigaImage(s, &fakePutter{})

	_, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "запрещённая тема"})
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку, получили: %v", err)
	}
	if !strings.Contains(err.Error(), "blacklist") {
		t.Fatalf("ошибка непонятная: %v", err)
	}
}

// TestGigaImageBadKey: ключ не принят — повторять нечего, говорим что проверить.
func TestGigaImageBadKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "нет", http.StatusUnauthorized)
	}))
	defer srv.Close()
	put := &fakePutter{}
	g := NewGigaImage("плохой-ключ", "", srv.Client(), put)
	g.oauthURL = srv.URL

	_, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "фон"})
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку, получили: %v", err)
	}
	if !strings.Contains(err.Error(), "GIGACHAT_KEY") {
		t.Fatalf("ошибка не подсказывает, что проверить: %v", err)
	}
}

// TestGigaImageFlaky: сервис заикается — повторяемая ошибка, очередь придёт снова.
func TestGigaImageFlaky(t *testing.T) {
	s := newImageServer(t)
	s.chatStatus = http.StatusBadGateway
	s.chatBody = "502"
	g := newTestGigaImage(s, &fakePutter{})

	_, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "фон"})
	if !domain.IsRetryable(err) {
		t.Fatalf("сбой сервиса должен быть retryable, получили: %v", err)
	}
}

// TestGigaImageEmptyPrompt: пустое задание не уезжает вовсе.
func TestGigaImageEmptyPrompt(t *testing.T) {
	s := newImageServer(t)
	g := newTestGigaImage(s, &fakePutter{})

	if _, err := g.Cover(context.Background(), domain.ImagePrompt{Text: "  "}); err == nil {
		t.Fatal("пустое задание должно падать")
	} else if domain.IsRetryable(err) {
		t.Fatal("пустое задание не повторяем")
	}
	if len(s.texts) != 0 {
		t.Fatal("сервиса не должны были звать")
	}
}
