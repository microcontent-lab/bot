package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: value-объекты без ID: Question, Article, Summary, Post, ImagePrompt, Image.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (strings).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: value-объекты контента объявлены.

import "strings"

// Question — вопрос ребёнка или тема. Свой тип, чтобы не перепутать с постом или статьёй.
type Question struct{ Text string }

// NewQuestion обрезает пробелы и проверяет: пустой вопрос — плохие данные.
func NewQuestion(text string) (Question, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Question{}, NewValidation("пустой вопрос", ErrEmptyQuestion)
	}
	return Question{Text: text}, nil
}

// Article — источник фактов: статья по ссылке (Хабр, Википедия).
type Article struct {
	SourceURL string // откуда взята статья
	Title     string
	Body      string // текст статьи
	License   string // лицензия источника: cc-by-sa (Википедия), авторская (Хабр)
	Language  string // язык статьи: ru, en
}

// Summary — выжимка фактов по теме (детский режим: «собрали факты»).
type Summary struct{ Text string }

// Post — текст поста, готовый к отправке на площадку.
type Post struct{ Text string }

// ImagePrompt — задание рисовалке: что изобразить на обложке или карточке.
type ImagePrompt struct {
	Text string `json:"text"`
}

// Image — готовая картинка, лежащая в хранилище.
type Image struct {
	BlobKey string // адрес файла в хранилище
}
