package usecase

// СЛОЙ: usecase. ЗАДАЧА: шаг 14.
// ОТВЕТСТВЕННОСТЬ: собрать Post -> по каждой платформе проверить Publication (published -> пропустить) -> Publish -> обновить статусы.
// МОЖНО ИМПОРТИРОВАТЬ: context, internal/domain.
// НЕЛЬЗЯ: знать про VK/Max/Telegram API и SQL.
// ПОРТЫ: ItemRepository, PublicationRepository, Publisher.
// ГОТОВО, КОГДА: идемпотентность публикации проверена тестом (без дублей).
