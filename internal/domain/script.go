package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain), поля дополнены в feat/domain-fields.
// ОТВЕТСТВЕННОСТЬ: сюжет Script со сценами (текст + ключевое слово) и наши персонажи Character.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (fmt, strings).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: Script проверяет структуру сцен, Character описывает карточку персонажа.

import (
	"fmt"
	"strings"
)

// Scene — одна сцена истории: что происходит и какое слово показать крупно.
type Scene struct {
	No      int         `json:"no"`      // номер по порядку: начинается с 1, без пропусков
	Text    string      `json:"text"`    // что происходит: фраза для озвучки
	Keyword string      `json:"keyword"` // ключевое слово: крупным текстом на экране
	Visual  ImagePrompt `json:"visual"`  // что нарисовать к сцене
}

// Script — история целиком: упорядоченные сцены.
type Script struct {
	Scenes []Scene `json:"scenes"`
}

// NewScript собирает историю и проверяет: сцены есть, нумерация с 1 без пропусков,
// у каждой сцены есть текст и ключевое слово.
func NewScript(scenes []Scene) (Script, error) {
	if len(scenes) == 0 {
		return Script{}, NewValidation("история без сцен", ErrEmptyAIResult)
	}
	for i, s := range scenes {
		if s.No != i+1 {
			return Script{}, NewValidation(
				fmt.Sprintf("сцена %d: номер %d", i+1, s.No), ErrBadScript)
		}
		if strings.TrimSpace(s.Text) == "" {
			return Script{}, NewValidation(
				fmt.Sprintf("сцена %d без текста", i+1), ErrEmptyAIResult)
		}
		if strings.TrimSpace(s.Keyword) == "" {
			return Script{}, NewValidation(
				fmt.Sprintf("сцена %d без ключевого слова", i+1), ErrBadScript)
		}
	}
	return Script{Scenes: scenes}, nil
}

// Character — НАШ персонаж: образ придуман нами, карточка дословно идёт в промпт рисовалке.
// Поля зеркалят библию персонажей (docs/characters.md).
type Character struct {
	Name   string // имя
	Look   string // внешность: цвет, форма, одежда, отличительная деталь
	Temper string // характер: 2–3 черты
	Speech string // как говорит, любимая фраза
	Role   string // роль в сюжете: задаёт вопрос / объясняет / ошибается и исправляется
}
