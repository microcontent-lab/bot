package main

// ФАЙЛ: cmd/bot/main.go
// СЛОЙ: точка входа процесса bot. ЗАДАЧА: шаг 9 — подкоманда migrate; шаг 11 — запуск админ-бота.
// ОТВЕТСТВЕННОСТЬ: собрать зависимости (конфиг, БД, очередь, адаптеры) и запустить админ-бота Telegram.
// НЕЛЬЗЯ: писать здесь бизнес-логику — она живёт в internal/usecase.

import (
	"fmt"
	"os"
)

func main() {
	// «bot migrate up|down» — работа с миграциями базы, бот не запускается.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(os.Args[2:]); err != nil {
			fail(err)
		}
		return
	}
	// Без аргументов — админ-бот Telegram.
	if err := runBot(); err != nil {
		fail(err)
	}
}

// fail печатает ошибку и завершает процесс с кодом 1.
func fail(err error) {
	fmt.Fprintln(os.Stderr, "ошибка:", err)
	os.Exit(1)
}
