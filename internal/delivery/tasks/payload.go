package tasks

// СЛОЙ: delivery. ЗАДАЧА: шаг 10 (feat/queue).
// ОТВЕТСТВЕННОСТЬ: тип задачи и её payload — общий контракт постановщика (adapter/queue) и воркера.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (encoding/json, fmt).
// НЕЛЬЗЯ: тянуть зависимости от БД/HTTP сюда.
// ГОТОВО, КОГДА: тип и payload описаны для process; publish добавится на шаге 17.

import (
	"encoding/json"
	"fmt"
)

// TypeProcess — тип задачи «обработать карточку»: от статьи до готового ролика.
const TypeProcess = "process"

// ProcessPayload — данные задачи обработки: ID карточки.
type ProcessPayload struct {
	ItemID int64 `json:"item_id"`
}

// Encode превращает payload в байты для очереди.
func (p ProcessPayload) Encode() ([]byte, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("не могу закодировать payload: %w", err)
	}
	return b, nil
}

// DecodeProcess читает payload задачи из байтов; без ID карточки — ошибка.
func DecodeProcess(b []byte) (ProcessPayload, error) {
	var p ProcessPayload
	if err := json.Unmarshal(b, &p); err != nil {
		return ProcessPayload{}, fmt.Errorf("не могу разобрать payload: %w", err)
	}
	if p.ItemID <= 0 {
		return ProcessPayload{}, fmt.Errorf("в payload нет ID карточки: %q", b)
	}
	return p, nil
}
