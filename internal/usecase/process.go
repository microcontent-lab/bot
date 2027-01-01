package usecase

// СЛОЙ: usecase. ЗАДАЧА: виток «красота» (feat/cover) — ролик получает нейро-фон.
// ОТВЕТСТВЕННОСТЬ: работа по карточке — статья → история из сцен → аудио сцен → фон → ролик.
// Премодерация (шаг 16) подключится сюда же.
// МОЖНО ИМПОРТИРОВАТЬ: context, fmt, internal/domain.
// НЕЛЬЗЯ: знать про конкретные API, SQL, Telegram, Asynq.
// ПОРТЫ: ItemRepository, AssetRepository, BlobStorage, ArticleFetcher, ScriptWriter,
// SpeechSynthesizer, CoverGenerator, VideoRenderer, AdminNotifier.
// ГОТОВО, КОГДА: повторяемая ошибка возвращается (очередь повторит), неповторяемая переводит
// карточку в failed и сообщает админу; двойная задача безвредна — готовое не переделывается.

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

// Process — работа по карточке: статья → сценарий → озвучка сцен → ролик.
// Каждый этап сначала переводит статус, потом делает работу. Повтор задачи
// подхватывает с места сбоя: сценарий, готовые сцены и ролик не делаются заново.
// Ошибку решает домен: повторяемую возвращаем как есть (очередь повторит задачу),
// неповторяемую переводим карточку в failed и сообщаем админу.
func (u *Usecase) Process(ctx context.Context, itemID int64) error {
	item, err := u.Items.ByID(ctx, itemID)
	if err != nil {
		return err // нет карточки — повторять нечего; сломалась база — очередь повторит
	}
	if !inWork(item.Status) {
		return nil // карточка уже прошла рабочую зону — задачу считаем выполненной
	}
	if item.Script == nil {
		if err := u.writeScript(ctx, item); err != nil {
			return err
		}
	}
	// Этап озвучки: статус меняется ДО работы над ним. При повторе задачи карточка
	// уже в generating_assets — переводить не нужно (домен такие переходы запрещает).
	if item.Status == domain.StatusSummarizing {
		if err := item.Move(domain.StatusGeneratingAssets); err != nil {
			return err
		}
		if err := u.Items.Save(ctx, item); err != nil {
			return err
		}
	}
	if err := u.speakScenes(ctx, item); err != nil {
		return err
	}
	return u.renderVideo(ctx, item)
}

// writeScript достаёт статью и пишет по ней историю из сцен; сценарий остаётся в карточке.
func (u *Usecase) writeScript(ctx context.Context, item *domain.Item) error {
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

	// Этап сценария: статус меняется ДО работы над ним.
	if item.Status == domain.StatusExtracting {
		if err := item.Move(domain.StatusSummarizing); err != nil {
			return err
		}
		if err := u.Items.Save(ctx, item); err != nil {
			return err
		}
	}

	script, err := u.Scripts.Write(ctx, article)
	if err != nil {
		if domain.IsRetryable(err) {
			return err // ИИ ответил пустотой или браком — очередь повторит задачу
		}
		return u.fail(ctx, item, err)
	}
	item.Script = &script
	return u.Items.Save(ctx, item)
}

// speakScenes озвучивает сцены истории и складывает аудио в хранилище.
// Уже озвученные сцены пропускаются: повтор задачи после сбоя не озвучивает всё заново.
func (u *Usecase) speakScenes(ctx context.Context, item *domain.Item) error {
	if u.Voice == nil {
		return u.fail(ctx, item, domain.NewValidation("озвучка не настроена (VOICE_URL)", nil))
	}
	if item.Script == nil {
		return nil // сценария нет — нечего озвучивать; writeScript вернул бы ошибку раньше
	}
	have, err := u.spokenScenes(ctx, item.ID)
	if err != nil {
		return err // база — внешний сервис: ошибка повторяемая, вернём её как есть
	}
	for _, scene := range item.Script.Scenes {
		if have[scene.No] {
			continue // эта сцена уже озвучена — не тратим силы повторно
		}
		wav, err := u.Voice.Speak(ctx, scene.Text)
		if err != nil {
			if domain.IsRetryable(err) {
				return err // сайдкар озвучки слёг — очередь повторит задачу
			}
			return u.fail(ctx, item, err)
		}
		key := fmt.Sprintf("audio/%d/%02d.wav", item.ID, scene.No)
		if err := u.Blobs.Put(ctx, key, wav, "audio/wav"); err != nil {
			return err // склад — внешний сервис: ошибка повторяемая, вернём её как есть
		}
		asset, err := domain.NewAsset(item.ID, domain.KindAudio, scene.No, key)
		if err != nil {
			return err // вид и адрес здесь всегда честные — на практике сюда не дойдём
		}
		if err := u.Assets.Save(ctx, &asset); err != nil {
			return err
		}
	}
	return nil
}

// spokenScenes собирает номера уже озвученных сцен карточки.
func (u *Usecase) spokenScenes(ctx context.Context, itemID int64) (map[int]bool, error) {
	assets, err := u.Assets.ByItem(ctx, itemID)
	if err != nil {
		return nil, err
	}
	have := make(map[int]bool, len(assets))
	for _, a := range assets {
		if a.Kind == domain.KindAudio {
			have[a.No] = true
		}
	}
	return have, nil
}

// renderVideo собирает из сцен и озвучки вертикальный ролик и переводит карточку
// на премодерацию. Ролик уже собран — не собираем заново: повтор задачи бесплатен.
func (u *Usecase) renderVideo(ctx context.Context, item *domain.Item) error {
	if u.Video == nil {
		return u.fail(ctx, item, domain.NewValidation("сборка ролика не настроена (FFMPEG_PATH)", nil))
	}
	if item.Script == nil {
		return nil // сценария нет — нечего собирать; writeScript вернул бы ошибку раньше
	}
	assets, err := u.Assets.ByItem(ctx, item.ID)
	if err != nil {
		return err // база — внешний сервис: ошибка повторяемая, вернём её как есть
	}
	// Озвучки всех сцен на месте? За это отвечает speakScenes; здесь сверяем ещё раз —
	// и заодно собираем адреса аудио по номерам сцен.
	keys := make([]string, len(item.Script.Scenes))
	done := false
	for _, a := range assets {
		switch {
		case a.Kind == domain.KindVideo:
			done = true // ролик уже собран при прошлом заходе
		case a.Kind == domain.KindAudio && a.No >= 1 && a.No <= len(keys):
			keys[a.No-1] = a.BlobKey
		}
	}
	if !done {
		for _, k := range keys {
			if k == "" {
				return u.fail(ctx, item, domain.NewValidation(
					fmt.Sprintf("озвучка сцен неполная — ролик собрать нельзя, сцен с аудио %d из %d",
						len(keys), len(keys)), nil))
			}
		}
		// Фон ролика: нейро-картинка, если рисовалка настроена; нет — рендер возьмёт градиент.
		bgKey, err := u.drawCover(ctx, item, assets)
		if err != nil {
			return err
		}
		videoKey, err := u.Video.Render(ctx, *item.Script, bgKey, keys)
		if err != nil {
			if domain.IsRetryable(err) {
				return err // ffmpeg или склад споткнулись — очередь повторит задачу
			}
			return u.fail(ctx, item, err)
		}
		asset, err := domain.NewAsset(item.ID, domain.KindVideo, 0, videoKey)
		if err != nil {
			return err
		}
		if err := u.Assets.Save(ctx, &asset); err != nil {
			return err
		}
	}

	// Ролик готов — карточка уходит на премодерацию; дальше решает человек (шаг 16).
	// Смена статуса отдельна от рендера: сбой между ними лечится повтором задачи
	// (ролик уже собран, второй раз не рендерим — просто до-переводим статус).
	if item.Status == domain.StatusGeneratingAssets {
		if err := item.Move(domain.StatusAwaitingModeration); err != nil {
			return err
		}
		return u.Items.Save(ctx, item)
	}
	return nil
}

// drawCover рисует фон ролика и запоминает его в карточке; нарисованный не перерисовываем.
// Пустой адрес возврата — рисовалки нет или фон не нужен: рендер возьмёт свой градиент.
func (u *Usecase) drawCover(ctx context.Context, item *domain.Item, assets []domain.Asset) (string, error) {
	for _, a := range assets {
		if a.Kind == domain.KindCover {
			return a.BlobKey, nil // фон уже нарисован при прошлом заходе
		}
	}
	if u.Covers == nil {
		return "", nil // рисовалка не настроена — рендер нарисует встроенный градиент
	}
	img, err := u.Covers.Cover(ctx, domain.ImagePrompt{Text: coverPrompt(item)})
	if err != nil {
		if domain.IsRetryable(err) {
			return "", err // нейронка споткнулась — очередь повторит задачу
		}
		return "", u.fail(ctx, item, err)
	}
	asset, err := domain.NewAsset(item.ID, domain.KindCover, 0, img.BlobKey)
	if err != nil {
		return "", err // вид и адрес здесь всегда честные — на практике сюда не дойдём
	}
	if err := u.Assets.Save(ctx, &asset); err != nil {
		return "", err
	}
	return img.BlobKey, nil
}

// coverPrompt — задание рисовалке: яркая обложка с человеком по теме статьи.
// Правка владельца (29.12.2026): тёмные минималистичные фоны «фигня» — обложки
// нужны сочные, с людьми и во весь кадр, а не узкой полосой на белом фоне.
func coverPrompt(item *domain.Item) string {
	return "Нарисуй яркую обложку для вертикального ролика (формат 9:16, во весь кадр, без полей): " +
		"живой человек в сцене по теме «" + item.Question.Text +
		"». Сочные насыщенные цвета, выразительный свет, крупный план, " +
		"фотографичное качество, без текста и надписей."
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
