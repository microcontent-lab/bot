package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: сюжет Script со сценами и наши персонажи Character.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (fmt).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: Script проверяет структуру сцен, Character описывает карточку персонажа.

import "fmt"

// Scene — одна сцена сюжета: что происходит и что нарисовать.
type Scene struct {
	No     int         // номер по порядку: начинается с 1, без пропусков
	Text   string      // что происходит (текст озвучки и карточки)
	Visual ImagePrompt // что нарисовать к сцене
}

// Script — сюжет целиком: упорядоченные сцены с нашими персонажами.
type Script struct {
	Scenes []Scene
}

// NewScript собирает сюжет и проверяет: сцены есть, нумерация с 1 без пропусков, тексты не пустые.
func NewScript(scenes []Scene) (Script, error) {
	if len(scenes) == 0 {
		return Script{}, NewValidation("сюжет без сцен", ErrEmptyAIResult)
	}
	for i, s := range scenes {
		if s.No != i+1 {
			return Script{}, NewValidation(
				fmt.Sprintf("сцена %d: номер %d", i+1, s.No), ErrBadScript)
		}
		if s.Text == "" {
			return Script{}, NewValidation(
				fmt.Sprintf("сцена %d без текста", i+1), ErrEmptyAIResult)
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
