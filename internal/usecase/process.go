package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 12 (feat/fetch).
// ОТВЕТСТВЕННОСТЬ: работа по карточке — достать статью и собрать факты.
// Статус меняется ДО этапа; сценарий (шаг 13), озвучка (14) и ролик (15) подключатся сюда же.
// МОЖНО ИМПОРТИРОВАТЬ: context, fmt, internal/domain.
// НЕЛЬЗЯ: знать про конкретные API, SQL, Telegram, Asynq.
// ПОРТЫ: ItemRepository, ArticleFetcher, AdminNotifier.
// ГОТОВО, КОГДА: повторяемая ошибка возвращается (очередь повторит), неповторяемая переводит
// карточку в failed и сообщает админу; двойная задача в очереди безвредна.

import (
	"context"
	"fmt"

	"github.com/microcontent-lab/bot/internal/domain"
)

// inWork отвечает, находится ли карточка в рабочей зоне конвейера.
// Вышедшие из неё (на проверке, одобрено, публикуется, опубликовано, завернуто, провалено)
// воркер пропускает: двойная задача и повтор после сбоя ничего не ломают.
func inWork(s domain.ItemStatus) bool {
	switch s {
	case domain.StatusNew,
		domain.StatusExtracting,
		domain.StatusSummarizing,
		domain.StatusGeneratingAssets:
		return true
	}
	return false
}

// Process — работа по карточке: достать статью и собрать её факты.
// Сейчас конвейер заканчивается сбором фактов: карточка остаётся в extracting,
// заголовок статьи становится текстом карточки. Ошибку решает домен:
// повторяемую возвращаем как есть (очередь повторит задачу), неповторяемую
// переводим карточку в failed и сообщаем админу.
func (u *Usecase) Process(ctx context.Context, itemID int64) error {
	item, err := u.Items.ByID(ctx, itemID)
	if err != nil {
		return err // нет карточки — повторять нечего; сломалась база — очередь повторит
	}
	if !inWork(item.Status) {
		return nil // карточка уже прошла рабочую зону — задачу считаем выполненной
	}
	if item.Status == domain.StatusNew {
		if err := item.Move(domain.StatusExtracting); err != nil {
			return err
		}
		if err := u.Items.Save(ctx, item); err != nil {
			return err
		}
	}
	if item.SourceURL == "" {
		// Вход «тема текстом» отложен (см. BACKLOG): карточка без ссылки обработать нечем.
		return u.fail(ctx, item, domain.NewValidation("карточка без ссылки-источника", nil))
	}

	article, err := u.Articles.Fetch(ctx, item.SourceURL)
	if err != nil {
		if domain.IsRetryable(err) {
			return err // сеть или сайт сломались — очередь повторит задачу
		}
		return u.fail(ctx, item, err) // сайт не поддерживается или страница битая — повторять нечего
	}

	// В тексте карточки до сих пор лежала ссылка; теперь там заголовок статьи.
	item.Question = domain.Question{Text: article.Title}
	if err := u.Items.Save(ctx, item); err != nil {
		return err
	}
	// Статья собрана и готова в памяти для следующих этапов: сценарий — шаг 13,
	// озвучка — 14, ролик — 15. Пока карточка остаётся в extracting.
	_ = article
	return nil
}

// fail переводит карточку в failed, сообщает админу и возвращает исходную ошибку.
// Не удалось пометить карточку — возвращаем ошибку сохранения: она повторяемая,
// очередь придёт снова и пометит в следующий раз. Сбой уведомления админу не критичен.
func (u *Usecase) fail(ctx context.Context, item *domain.Item, cause error) error {
	if err := item.Move(domain.StatusFailed); err != nil {
		return fmt.Errorf("карточка %d: %w; и не могу пометить её failed: %w", item.ID, cause, err)
	}
	if err := u.Items.Save(ctx, item); err != nil {
		return fmt.Errorf("карточка %d не помечена failed (%v): %w", item.ID, cause, err)
	}
	if u.Admin != nil {
		_ = u.Admin.Notify(ctx, fmt.Sprintf("Карточка №%d не обработана: %v", item.ID, cause))
	}
	return cause
}
