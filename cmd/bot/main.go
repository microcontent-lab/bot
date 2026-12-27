package main

// ФАЙЛ: cmd/bot/main.go
// СЛОЙ: точка входа процесса bot. ЗАДАЧА: шаг 9 — подкоманда migrate; запуск админ-бота — шаг 11.
// ОТВЕТСТВЕННОСТЬ: собрать зависимости (конфиг, БД, очередь, адаптеры) и запустить админ-бота Telegram.
// НЕЛЬЗЯ: писать здесь бизнес-логику — она живёт в internal/usecase.

import (
	"fmt"
	"os"
)

func main() {
	// «bot migrate up|down» — единственная команда процесса до шага 11.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "ошибка:", err)
			os.Exit(1)
		}
		return
	}
	// Запуск админ-бота Telegram — шаг 11 (feat/ingest).
}
