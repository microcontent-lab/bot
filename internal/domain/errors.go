package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: ошибки-сентинелы, UpstreamError, ValidationError, IsRetryable — единое правило ретраев.
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (context, errors, fmt).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: IsRetryable — единое правило ретраев, его вызывает delivery/tasks.

import (
	"context"
	"errors"
	"fmt"
)

// Сентинелы — готовые «штампы» ошибок домена. Сравнивать через errors.Is, заново не создавать.
var (
	ErrNotFound          = errors.New("не найдено")
	ErrInvalidTransition = errors.New("недопустимый переход статуса")
	ErrEmptyQuestion     = errors.New("пустой вопрос")
	ErrEmptyAIResult     = errors.New("ИИ вернул пустой результат")
	ErrBadScript         = errors.New("ИИ вернул сломанный сюжет")
	ErrNotAdmin          = errors.New("команда только для админа")
	ErrAlreadyPublished  = errors.New("уже опубликовано")
)

// UpstreamError — сломался внешний сервис (ИИ, хранилище, площадка). Такую ошибку можно повторить.
type UpstreamError struct {
	Service string // какой сервис сломался: gigachat, minio, telegram…
	Err     error  // исходная причина
}

// Error даёт человекочитаемый текст с именем сервиса.
func (e *UpstreamError) Error() string {
	return fmt.Sprintf("сервис %s: %v", e.Service, e.Err)
}

// Unwrap открывает исходную ошибку — errors.Is/As работают по всей цепочке.
func (e *UpstreamError) Unwrap() error { return e.Err }

// NewUpstream оборачивает ошибку внешнего сервиса именем сервиса.
func NewUpstream(service string, err error) *UpstreamError {
	return &UpstreamError{Service: service, Err: err}
}

// ValidationError — плохие данные по нашей вине; повторять попытку бессмысленно.
type ValidationError struct {
	What string // что именно не так
	Err  error  // причина-сентинел, если она есть; может быть пустой
}

// Error даёт человекочитаемый текст.
func (e *ValidationError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("плохие данные: %s", e.What)
	}
	return fmt.Sprintf("плохие данные: %s: %v", e.What, e.Err)
}

// Unwrap открывает причину.
func (e *ValidationError) Unwrap() error { return e.Err }

// NewValidation помечает данные как плохие: что не так и какой сентинел-причина.
func NewValidation(what string, err error) *ValidationError {
	return &ValidationError{What: what, Err: err}
}

// IsRetryable — ЕДИНСТВЕННОЕ правило «повторять ли попытку»; его зовёт delivery/tasks.
// Порядок проверок важен: нестабильность ИИ смотрим раньше «плохих данных»,
// иначе брак от ИИ, завёрнутый в ValidationError, никогда не повторится.
func IsRetryable(err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, context.Canceled):
		return false // нас самих отменили — не дёргаемся
	case errors.Is(err, context.DeadlineExceeded):
		return true // внешний сервис не успел — попробуем ещё раз
	case errors.Is(err, ErrEmptyAIResult), errors.Is(err, ErrBadScript):
		return true // ИИ ответил пустотой или браком — запрос повторим
	}
	var up *UpstreamError
	if errors.As(err, &up) {
		return true // сломался внешний сервис — повторим
	}
	var ve *ValidationError
	if errors.As(err, &ve) {
		return false // плохие данные — повторение бессмысленно
	}
	return false // незнакомая ошибка — не гадаем, не повторяем
}
