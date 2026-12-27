package fetcher

// СЛОЙ: adapter. ЗАДАЧА: шаг 12 (feat/fetch).
// ОТВЕТСТВЕННОСТЬ: сборщик статей Хабра: заголовок из og:title, текст из блока post-content-body.
// МОЖНО ИМПОРТИРОВАТЬ: context, strings, x/net/html, internal/domain.
// НЕЛЬЗЯ: импортировать usecase.
// ГОТОВО, КОГДА: статья Хабра превращается в domain.Article; битая страница — плохие данные.

import (
	"context"
	"strings"

	"github.com/microcontent-lab/bot/internal/domain"
)

// bodyID — id блока со текстом статьи на странице Хабра.
const bodyID = "post-content-body"

// habr достаёт статью Хабра по ссылке. Текст — чужой авторский: используем только
// как источник фактов, лицензия в Article помечается как авторская.
func (f *Fetcher) habr(ctx context.Context, rawURL string) (domain.Article, error) {
	page, err := f.getHTML(ctx, "habr", rawURL, habrUA)
	if err != nil {
		return domain.Article{}, err
	}

	title, ok := metaContent(page, "og:title")
	title = strings.TrimSpace(title)
	if !ok || title == "" {
		return domain.Article{}, domain.NewValidation("на странице Хабра нет заголовка: "+rawURL, nil)
	}
	bodyNode := byID(page, bodyID)
	if bodyNode == nil {
		return domain.Article{}, domain.NewValidation("на странице Хабра нет текста статьи: "+rawURL, nil)
	}
	body := textOf(bodyNode)
	if body == "" {
		return domain.Article{}, domain.NewValidation("текст статьи Хабра пуст: "+rawURL, nil)
	}

	return domain.Article{
		SourceURL: rawURL,
		Title:     title,
		Body:      body,
		License:   "author", // авторская: дословное копирование запрещено, только пересказ
		Language:  "ru",
	}, nil
}
