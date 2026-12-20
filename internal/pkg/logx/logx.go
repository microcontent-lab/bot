package logx

// СЛОЙ: pkg. ЗАДАЧА: шаг 5.
// ОТВЕТСТВЕННОСТЬ: обёртка над zap — единые поля job_id, item_id, stage для bot и worker.
// МОЖНО ИМПОРТИРОВАТЬ: os, go.uber.org/zap, go.uber.org/zap/zapcore.
// НЕЛЬЗЯ: импортировать доменные слои.
// ГОТОВО, КОГДА: единый формат логов для bot и worker.

import (
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New создаёт логгер сервиса с уровнем level; нечитаемый уровень заменяет на info.
func New(level string) *zap.Logger {
	enc := zap.NewProductionEncoderConfig()
	enc.EncodeTime = zapcore.ISO8601TimeEncoder
	core := zapcore.NewCore(zapcore.NewConsoleEncoder(enc), zapcore.Lock(os.Stdout), parseLevel(level))
	return zap.New(core)
}

// Job добавляет к логгеру поле job_id (идентификатор задачи в очереди).
func Job(l *zap.Logger, id string) *zap.Logger {
	return l.With(zap.String("job_id", id))
}

// Item добавляет к логгеру поле item_id (идентификатор контента).
func Item(l *zap.Logger, id int64) *zap.Logger {
	return l.With(zap.Int64("item_id", id))
}

// Stage добавляет к логгеру поле stage (текущий этап конвейера).
func Stage(l *zap.Logger, name string) *zap.Logger {
	return l.With(zap.String("stage", name))
}

// parseLevel переводит строку уровня в zapcore.Level; мусор считает уровнем info.
func parseLevel(level string) zapcore.Level {
	var lv zapcore.Level
	if err := lv.UnmarshalText([]byte(level)); err != nil {
		return zapcore.InfoLevel
	}
	return lv
}
