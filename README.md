# microcontent-lab/bot

Сервис переработки длинного контента в микроформаты.

## Что умеет (целевое)
- Забирает статьи (Хабр, сайты) и YouTube-видео.
- Делает конспект, обложку, схему, короткий ролик с озвучкой.
- Публикует в Telegram, Max, VK после премодерации.

## Стек
Go, PostgreSQL, Redis (Asynq), MinIO, ffmpeg, yt-dlp.

## AI
- Текст: GigaChat (старт), далее Qwen/DeepSeek через RU-агрегатор.
- Картинки: Kandinsky/GigaChat, далее Qwen-image.
- Озвучка: Yandex SpeechKit + Silero.

## Как работаем
- Ветка → pull request → апрув напарника → merge.
- Прямые пуши в `main` запрещены защитой ветки.

## Статус
Спринт 0: фундамент.