# BACKLOG

Список шагов по порядку. Каждый шаг = отдельная ветка и PR.
Статусы: ГОТОВО / В РАБОТЕ / ОЧЕРЕДЬ. Критерий готовности — после каждого шага.
Направление: детский образовательный микроконтент (вопрос → сюжет с нашими
персонажами → ролик/карточки/пост). Правила контента — в PROJECT_CONTEXT.md.

## ГОТОВО
1. docs/readme — README переписан под проект. (PR #1)
2. chore/go-module — go.mod, cmd/bot, cmd/worker, .gitattributes. (PR #2)
3. feat/skeleton — скелет всех слоёв: 50 .go-заглушек с паспортами + инфра-каркас
   (migrations, docs-заглушки, compose, Dockerfile, Makefile), защита папки промтов
   в .gitignore. Сборка зелёная. (PR #3)
4. docs/content — docs и README переведены на детское направление: правила
   контента (свой визуал, без чужих отрывков, 436-ФЗ), шаги под вопрос и сценарий. (этот PR)

## ОЧЕРЕДЬ
5. feat/config — internal/config (чтение .env, валидация, ProxyURL по адаптерам),
   internal/pkg/logx (slog: job_id, item_id, stage), полный .env.example.
   Готово, когда: Load падает с понятной ошибкой при отсутствии обязательной
   переменной; тест на Load зелёный.
6. chore/infra — docker-compose.yml (Postgres, Redis, MinIO, asynqmon) и Makefile
   (up/down/test/lint/migrate/run-bot/run-worker).
   Готово, когда: make up поднимает контейнеры, make down останавливает.
7. feat/domain — сущности Item, Asset, Publication, Moderation; статусы и переходы;
   ошибки-сентинелы, UpstreamError, ValidationError, IsRetryable. Value-объекты:
   Question, Script (сцены), Character (наши персонажи), Article (источник фактов).
   Пишет владелец с разбором.
   Готово, когда: табличный тест переходов покрывает все разрешённые и запрещённые пары.
8. feat/ports — usecase/interface.go + usecase.go (структура Usecase, New).
   Состав портов уточняем на шаге: ScriptWriter (сценарий из вопроса и фактов)
   вместо Summarizer как основной; ArticleFetcher — опциональный источник фактов;
   остальные порты по архитектуре.
   Готово, когда: New принимает все порты; пакет компилируется без реализаций.
9. feat/storage — postgres/pool + миграции 0001 + item_repo.
   Готово, когда: migrate up/down работает; ErrNoRows маппится в domain.ErrNotFound; тест на реальном PG из compose.
10. feat/queue — adapter/queue/asynq (client, enqueuer) + delivery/tasks (mux, payload,
    process_handler) + сборка cmd/worker.
    Готово, когда: worker поднимается и берёт задачу из очереди.
11. feat/ingest — delivery/telegram (admin_bot, router, add_handler) + usecase/ingest.
    Вход: вопрос/тема от админа; ссылка — опционально как источник фактов.
    Готово, когда: /add создаёт Item и ставит задачу; пустой вопрос отклоняется; дубль не создаёт второй Item.
12. feat/process — usecase/process + adapter/fetcher (факты по ссылке, опционально)
    + asset_repo + minio blob. Пайплайн: вопрос → факты → сценарий → карточки/обложка
    → озвучка → awaiting_moderation → превью админу.
    Готово, когда: вопрос проходит весь путь до превью с кнопками.
13. feat/ai — adapter/ai/client + gigachat (ScriptWriter, CoverGenerator).
    Промпты: детский тон, безопасность, наши персонажи по описанию из docs/characters.md.
    Готово, когда: реальный вызов даёт сценарий; пустой ответ → domain.ErrEmptyAIResult.
14. feat/moderate — preview + callback + usecase/moderate (Approve/Reject/Retry).
    В превью — детский чек-лист: возрастная маркировка, факты, тон, свой визуал.
    Готово, когда: повторный клик идемпотентен; не-админ получает ErrNotAdmin.
15. feat/publish — telegram/publisher + usecase/publish.
    Готово, когда: первый реальный пост в канал; повторный publish не дублирует.

## ЭТАП 2+ (после MVP)
vk/publisher, max/publisher, publish_handler, kandinsky, qwen, speechkit, silero,
ytdlp, ffmpeg, kroki, redis-кэш и rate-limit, postgres/tx.
Вертикальный ролик ffmpeg (карточки + субтитры + голос) — после текстово-голосового MVP.
