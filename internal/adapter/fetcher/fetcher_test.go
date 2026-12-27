package fetcher

// Сборщики статей без сети: страницы Хабра и ответы API Википедии подменены локальным сервером.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
)

// habrPage — страница Хабра с заголовком, телом статьи и лишней разметкой.
const habrPage = `<!DOCTYPE html><html><head>
<meta property="og:title" content="Как работает холодильник">
</head><body>
<div>шапка сайта</div>
<div id="post-content-body"><p>Холодильник отводит тепло.</p>
<script>не текст</script><style>.x{}</style><noscript>подсказка</noscript>
<p>Компрессор сжимает газ.</p></div>
</body></html>`

// newFetcherOn поднимает локальный сервер с ответчиком и сборщик, смотрящий на него.
func newFetcherOn(t *testing.T, handle http.HandlerFunc) (*Fetcher, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handle)
	t.Cleanup(srv.Close)
	f, err := New("")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	return f, srv
}

// TestHabr: заголовок из og:title, текст без script/style, лицензия авторская, язык русский.
func TestHabr(t *testing.T) {
	f, srv := newFetcherOn(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(habrPage))
	})

	art, err := f.habr(context.Background(), srv.URL+"/ru/articles/1/")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if art.Title != "Как работает холодильник" {
		t.Fatalf("заголовок %q", art.Title)
	}
	if !strings.Contains(art.Body, "отводит тепло") || !strings.Contains(art.Body, "Компрессор") {
		t.Fatalf("текст статьи не собран: %q", art.Body)
	}
	for _, junk := range []string{"не текст", "подсказка", "шапка сайта"} {
		if strings.Contains(art.Body, junk) {
			t.Fatalf("в текст попал мусор %q: %q", junk, art.Body)
		}
	}
	if art.License != "author" || art.Language != "ru" {
		t.Fatalf("лицензия %q, язык %q", art.License, art.Language)
	}
}

// TestHabrBroken: битые страницы Хабра — плохие данные, повторять нечего.
func TestHabrBroken(t *testing.T) {
	pages := map[string]string{
		"нет заголовка": `<!DOCTYPE html><html><head></head><body><div id="post-content-body">текст</div></body></html>`,
		"нет тела":      `<!DOCTYPE html><html><head><meta property="og:title" content="Заголовок"></head><body></body></html>`,
		"пустое тело":   `<!DOCTYPE html><html><head><meta property="og:title" content="Заголовок"></head><body><div id="post-content-body"> </div></body></html>`,
	}
	for name, page := range pages {
		t.Run(name, func(t *testing.T) {
			f, srv := newFetcherOn(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(page))
			})
			_, err := f.habr(context.Background(), srv.URL+"/x")
			var ve *domain.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("ждали плохие данные, получили: %v", err)
			}
			if domain.IsRetryable(err) {
				t.Fatal("битая страница не должна ретраиться")
			}
		})
	}
}

// TestHabrCodes: 404 — плохие данные; 500 и 429 — сбой сайта, повторяем.
func TestHabrCodes(t *testing.T) {
	codes := map[int]bool{404: false, 500: true, 429: true} // код → повторяемая ли ошибка
	for code, wantRetry := range codes {
		t.Run(http.StatusText(code), func(t *testing.T) {
			f, srv := newFetcherOn(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(code)
			})
			_, err := f.habr(context.Background(), srv.URL+"/x")
			if err == nil {
				t.Fatal("ждал ошибку")
			}
			if domain.IsRetryable(err) != wantRetry {
				t.Fatalf("HTTP %d: retryable=%v, ждали %v (%v)", code, !wantRetry, wantRetry, err)
			}
		})
	}
}

// TestWikipedia: чистый текст из API, заголовок настоящий (после перенаправления), cc-by-sa.
func TestWikipedia(t *testing.T) {
	f, srv := newFetcherOn(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/w/api.php" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.URL.Query().Get("titles"); got != "Холодильник" {
			t.Errorf("в API ушло название %q, ждали «Холодильник»", got)
		}
		_, _ = w.Write([]byte(`{"query":{"pages":{"55535":{"pageid":55535,"title":"Холодильник","extract":"Холодильник — устройство."}}}}`))
	})

	u, err := url.Parse(srv.URL + "/wiki/%D0%A5%D0%BE%D0%BB%D0%BE%D0%B4%D0%B8%D0%BB%D1%8C%D0%BD%D0%B8%D0%BA")
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	art, err := f.wikipedia(context.Background(), u)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if art.Title != "Холодильник" || art.Body != "Холодильник — устройство." {
		t.Fatalf("статья собрана не так: %+v", art)
	}
	if art.License != "cc-by-sa" {
		t.Fatalf("лицензия %q, ждали cc-by-sa", art.License)
	}
	// Язык берётся из поддомена; здесь сервер локальный, поэтому проверяется отдельно в TestWikiLang.
}

// TestWikipediaMissing: страницы нет — плохие данные, повторять нечего.
func TestWikipediaMissing(t *testing.T) {
	f, srv := newFetcherOn(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"query":{"pages":{"-1":{"title":"Нет такой","missing":""}}}}`))
	})
	u, _ := url.Parse(srv.URL + "/wiki/Нет_такой")

	_, err := f.wikipedia(context.Background(), u)
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемые плохие данные, получили: %v", err)
	}
}

// TestWikipediaBadURL: ссылка без названия страницы — плохие данные, без запроса к API.
func TestWikipediaBadURL(t *testing.T) {
	f, _ := newFetcherOn(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("API не должно было звать")
	})
	for _, raw := range []string{"https://ru.wikipedia.org/wiki/", "https://ru.wikipedia.org/"} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
		if _, err := f.wikipedia(context.Background(), u); err == nil {
			t.Fatalf("ссылка %q: ждал ошибку", raw)
		}
	}
}

// TestFetchDispatch: чужой сайт и мусор — плохие данные, сеть не трогаем.
func TestFetchDispatch(t *testing.T) {
	f, _ := newFetcherOn(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("сеть не должна была зваться")
	})
	for _, raw := range []string{"https://example.com/x", "не ссылка", ""} {
		_, err := f.Fetch(context.Background(), raw)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("ссылка %q: ждал плохие данные, получили: %v", raw, err)
		}
		if domain.IsRetryable(err) {
			t.Fatalf("ссылка %q: повторять нечего", raw)
		}
	}
}

// TestWikiLang: язык берётся из поддомена; без поддомена — en.
func TestWikiLang(t *testing.T) {
	cases := map[string]string{
		"ru.wikipedia.org": "ru",
		"en.wikipedia.org": "en",
		"wikipedia.org":    "en",
		"RU.Wikipedia.ORG": "ru",
	}
	for host, want := range cases {
		if got := wikiLang(host); got != want {
			t.Fatalf("wikiLang(%q) = %q, ждали %q", host, got, want)
		}
	}
}
