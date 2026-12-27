package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 11 (feat/ingest).
// ОТВЕТСТВЕННОСТЬ: принял ссылку → проверил → дедуп по ссылке → создал Item → поставил задачу в очередь.
// МОЖНО ИМПОРТИРОВАТЬ: context, errors, fmt, net/url, strings, internal/domain.
// НЕЛЬЗЯ: ходить в сеть и БД напрямую, знать про Telegram, Asynq, SQL.
// ПОРТЫ: ItemRepository, TaskEnqueuer.
// ГОТОВО, КОГДА: unit-тест на фейковых портах покрывает валидную ссылку, мусор, дубль, отказ очереди.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/microcontent-lab/bot/internal/domain"
)

// Ingest принимает ссылку на статью и заводит по ней работу: карточку и задачу в очереди.
// Возвращает ID карточки. dup = true, если карточка по этой ссылке уже была, — новая не заводится.
func (u *Usecase) Ingest(ctx context.Context, raw string) (id int64, dup bool, err error) {
	link, err := normURL(raw)
	if err != nil {
		return 0, false, err // мусор вместо ссылки: вина отправителя, повторять нечего
	}

	old, err := u.Items.BySourceURL(ctx, link)
	switch {
	case err == nil:
		return old.ID, true, u.requeue(ctx, old) // дубль: карточка уже есть
	case !errors.Is(err, domain.ErrNotFound):
		return 0, false, err // база сломалась: неизвестно, есть ли дубль, — ничего не создаём
	}

	// Статьи ещё нет, поэтому в тексте вопроса лежит ссылка; на шаге 12 её сменит заголовок статьи.
	item, err := domain.NewItem(domain.Question{Text: link})
	if err != nil {
		return 0, false, err
	}
	item.SourceURL = link
	if err := u.Items.Save(ctx, item); err != nil {
		return 0, false, err
	}
	if err := u.Tasks.EnqueueProcess(ctx, item.ID); err != nil {
		// Карточка остаётся в статусе new. Повторный /add той же ссылки найдёт её и поставит задачу ещё раз.
		return item.ID, false, fmt.Errorf("карточка %d создана, но задача не встала в очередь: %w", item.ID, err)
	}
	return item.ID, false, nil
}

// requeue ставит задачу для карточки-дубля, только если работа по ней так и не началась.
func (u *Usecase) requeue(ctx context.Context, item *domain.Item) error {
	if item.Status != domain.StatusNew {
		return nil // карточка уже в работе или обработана — мешать не нужно
	}
	return u.Tasks.EnqueueProcess(ctx, item.ID)
}

// trackingPrefix — метки перехода в ссылке (utm_source и родственные): на статью не влияют,
// а без чистки «статья?utm_source=telegram» считалась бы отдельной от «статья».
const trackingPrefix = "utm_"

// normURL проверяет, что это http(s)-ссылка, и приводит её к одному виду: хост в нижнем
// регистре, без #якоря, без меток перехода, остальные параметры по алфавиту. Так
// «HTTPS://Habr.com/x/?utm_source=tg#top» и «https://habr.com/x/» — одна и та же статья.
func normURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", domain.NewValidation("это не ссылка на статью: "+raw, nil)
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for key := range q {
		if strings.HasPrefix(strings.ToLower(key), trackingPrefix) {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode() // пустой набор кодируется пустой строкой
	return u.String(), nil
}
