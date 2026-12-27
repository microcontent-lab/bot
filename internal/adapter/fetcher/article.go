package fetcher

// СЛОЙ: adapter. ЗАДАЧА: шаг 12 (feat/fetch).
// ОТВЕТСТВЕННОСТЬ: ArticleFetcher — раскладывает ссылку по сайтам и зовёт нужный сборщик.
// РЕАЛИЗУЕТ ПОРТ: ArticleFetcher (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: context, encoding/json, fmt, io, net/http, net/url, strings, time, x/net/html, internal/domain, internal/pkg/httpx.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: Хабр и Википедия отдают domain.Article; чужой сайт — плохие данные, сбой сети — повторяемая ошибка.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/microcontent-lab/bot/internal/domain"
	"github.com/microcontent-lab/bot/internal/pkg/httpx"
)

const (
	// fetchTimeout — предел одного запроса к сайту-источнику.
	fetchTimeout = 20 * time.Second
	// maxBody — предел размера скачиваемой страницы: статьи больше 5 МБ не бывает,
	// а без предела злой ответ мог бы заполнить память.
	maxBody = 5 << 20
	// habrUA — браузерная подпись: Хабр не отвечает роботам без неё.
	habrUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	// wikiUA — подпись для API Википедии: движок просит указать клиента.
	wikiUA = "microcontent-lab-bot/0.1 (github.com/microcontent-lab/bot)"
)

// Fetcher достаёт статьи по ссылкам.
type Fetcher struct {
	client *http.Client
}

// New собирает сборщик статей. proxyURL пустой — ходим напрямую (источники наши и российские).
func New(proxyURL string) (*Fetcher, error) {
	client, err := httpx.NewClient(proxyURL, fetchTimeout)
	if err != nil {
		return nil, fmt.Errorf("не могу настроить HTTP-клиент сборщика статей: %w", err)
	}
	return &Fetcher{client: client}, nil
}

// Fetch возвращает статью по ссылке; сайт без сборщика — плохие данные, очередь задачу не повторит.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (domain.Article, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return domain.Article{}, domain.NewValidation("это не ссылка: "+rawURL, nil)
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "habr.com" || strings.HasSuffix(host, ".habr.com"):
		return f.habr(ctx, rawURL)
	case host == "wikipedia.org" || strings.HasSuffix(host, ".wikipedia.org"):
		return f.wikipedia(ctx, u)
	}
	return domain.Article{}, domain.NewValidation("сайт не поддерживается: "+host, nil)
}

// getHTML скачивает страницу и разбирает её в дерево HTML.
func (f *Fetcher) getHTML(ctx context.Context, service, rawURL, ua string) (*html.Node, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, domain.NewValidation("ссылка не собирается в запрос: "+rawURL, nil)
	}
	req.Header.Set("User-Agent", ua)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, domain.NewUpstream(service, fmt.Errorf("не могу открыть страницу: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(service, resp.StatusCode); err != nil {
		return nil, err
	}
	page, err := html.Parse(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, domain.NewUpstream(service, fmt.Errorf("страница не разбирается как HTML: %w", err))
	}
	return page, nil
}

// getJSON скачивает ответ и раскладывает его в dst как JSON.
func (f *Fetcher) getJSON(ctx context.Context, service, rawURL, ua string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return domain.NewValidation("ссылка не собирается в запрос: "+rawURL, nil)
	}
	req.Header.Set("User-Agent", ua)
	resp, err := f.client.Do(req)
	if err != nil {
		return domain.NewUpstream(service, fmt.Errorf("не могу вызвать API: %w", noURL(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := status(service, resp.StatusCode); err != nil {
		return err
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(dst); err != nil {
		return domain.NewUpstream(service, fmt.Errorf("ответ не разбирается как JSON: %w", err))
	}
	return nil
}

// status переводит код ответа сайта в ошибку по правилу ретраев:
// 4xx (кроме 429 «слишком много запросов») — страница не существует, повторять нечего;
// 5xx и 429 — сайт сломался или занят, попробуем позже.
func status(service string, code int) error {
	switch {
	case code < 400:
		return nil
	case code == http.StatusTooManyRequests || code >= 500:
		return domain.NewUpstream(service, fmt.Errorf("сайт ответил HTTP %d", code))
	}
	return domain.NewValidation(fmt.Sprintf("страница не открывается: HTTP %d", code), nil)
}

// metaContent ищет в HTML мета-тег <meta property="..."> и возвращает его content.
func metaContent(root *html.Node, property string) (string, bool) {
	var (
		found string
		ok    bool
	)
	walk(root, func(n *html.Node) {
		if ok || n.Type != html.ElementNode || n.Data != "meta" {
			return
		}
		var val string
		isWanted := false
		for _, a := range n.Attr {
			if a.Key == "property" && a.Val == property {
				isWanted = true
			}
			if a.Key == "content" {
				val = a.Val
			}
		}
		if isWanted {
			found, ok = val, true
		}
	})
	return found, ok
}

// byID ищет элемент с данным id.
func byID(root *html.Node, id string) *html.Node {
	var found *html.Node
	walk(root, func(n *html.Node) {
		if found != nil || n.Type != html.ElementNode {
			return
		}
		for _, a := range n.Attr {
			if a.Key == "id" && a.Val == id {
				found = n
			}
		}
	})
	return found
}

// textOf собирает видимый текст внутри узла: script, style и noscript не берём.
func textOf(n *html.Node) string {
	var b strings.Builder
	walk(n, func(cur *html.Node) {
		if cur.Type != html.TextNode {
			return
		}
		for p := cur.Parent; p != nil && p != n; p = p.Parent {
			if p.Data == "script" || p.Data == "style" || p.Data == "noscript" {
				return
			}
		}
		b.WriteString(cur.Data)
		b.WriteByte(' ')
	})
	return strings.Join(strings.Fields(b.String()), " ")
}

// walk обходит дерево HTML и зовёт visit для каждого узла.
func walk(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, visit)
	}
}

// noURL снимает с сетевой ошибки адрес запроса — оставляет только её причину.
func noURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
