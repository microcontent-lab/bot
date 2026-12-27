package fetcher

// СЛОЙ: adapter. ЗАДАЧА: шаг 12 (feat/fetch).
// ОТВЕТСТВЕННОСТЬ: сборщик статей Википедии через официальный API MediaWiki — чистый текст без разметки.
// МОЖНО ИМПОРТИРОВАТЬ: context, encoding/json, net/url, strings, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: статья Википедии превращается в domain.Article с лицензией cc-by-sa.

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/microcontent-lab/bot/internal/domain"
)

// wikiPage — одна страница в ответе API Википедии; missing непусто, если страницы нет.
type wikiPage struct {
	Title   string          `json:"title"`
	Extract string          `json:"extract"`
	Missing json.RawMessage `json:"missing"`
}

// wikiResponse — конверт ответа API: страницы по своим номерам.
type wikiResponse struct {
	Query struct {
		Pages map[string]wikiPage `json:"pages"`
	} `json:"query"`
}

// wikipedia достаёт статью Википедии по ссылке вида /wiki/<Название>.
// API отдаёт чистый текст (explaintext) и следует перенаправлениям — вернётся настоящее название.
func (f *Fetcher) wikipedia(ctx context.Context, u *url.URL) (domain.Article, error) {
	title := wikiTitle(u)
	if title == "" {
		return domain.Article{}, domain.NewValidation("в ссылке Википедии нет названия страницы: "+u.String(), nil)
	}

	api := *u
	api.Path = "/w/api.php"
	api.RawQuery = url.Values{
		"action":      {"query"},
		"prop":        {"extracts"},
		"explaintext": {"1"},
		"redirects":   {"1"},
		"format":      {"json"},
		"titles":      {title},
	}.Encode()

	var resp wikiResponse
	if err := f.getJSON(ctx, "wikipedia", api.String(), wikiUA, &resp); err != nil {
		return domain.Article{}, err
	}
	if len(resp.Query.Pages) == 0 {
		return domain.Article{}, domain.NewValidation("Википедия не нашла страницу «"+title+"»", nil)
	}
	var page wikiPage
	for _, p := range resp.Query.Pages {
		page = p // в ответе одна страница
	}
	if len(page.Missing) > 0 {
		return domain.Article{}, domain.NewValidation("в Википедии нет страницы «"+page.Title+"»", nil)
	}
	if strings.TrimSpace(page.Extract) == "" {
		return domain.Article{}, domain.NewValidation("у страницы «"+page.Title+"» нет текста", nil)
	}

	return domain.Article{
		SourceURL: u.String(),
		Title:     page.Title,
		Body:      page.Extract,
		License:   "cc-by-sa", // CC-BY-SA: в описании поста указываем источник
		Language:  wikiLang(u.Hostname()),
	}, nil
}

// wikiTitle достаёт название страницы из ссылки вида /wiki/<Название> (снятые проценты понимаем).
func wikiTitle(u *url.URL) string {
	seg := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(seg) != 2 || seg[0] != "wiki" {
		return ""
	}
	title, err := url.PathUnescape(seg[1])
	if err != nil {
		return ""
	}
	return strings.TrimSpace(title)
}

// wikiLang определяет язык по поддомену: ru.wikipedia.org → ru; без поддомена — en.
func wikiLang(host string) string {
	host = strings.ToLower(host)
	host = strings.TrimSuffix(host, ".wikipedia.org")
	if host == "wikipedia.org" || host == "" {
		return "en"
	}
	return host
}
