package ai

// СЛОЙ: adapter (исходящий). ЗАДАЧА: шаг 13 (feat/ai-script).
// ОТВЕТСТВЕННОСТЬ: общий HTTP-клиент ИИ-сервисов Сбера — TLS с российским УЦ, таймаут, без прокси.
// МОЖНО ИМПОРТИРОВАТЬ: crypto/tls, crypto/x509, errors, fmt, io/fs, net/http, time.
// НЕЛЬЗЯ: импортировать usecase; знать про домен и его правила.
// ГОТОВО, КОГДА: провайдеры в ai/ переиспользуют этот клиент; TLS к Сберу проходит без сторонних корней.

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"time"
)

// NewClient собирает HTTP-клиент для ИИ-сервисов Сбера: системные корни плюс российский УЦ,
// соединение строго прямое (Сбер — российский сервис, прокси не нужен).
func NewClient(timeout time.Duration) (*http.Client, error) {
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	added, err := fs.ReadDir(caFS, "certs")
	if err != nil {
		return nil, fmt.Errorf("не могу прочитать вшитые сертификаты УЦ: %w", err)
	}
	for _, name := range added {
		pem, err := caFS.ReadFile("certs/" + name.Name())
		if err != nil {
			return nil, fmt.Errorf("не могу прочитать %s: %w", name.Name(), err)
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("вшитый файл " + name.Name() + " не разбирается как сертификат")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // только напрямую
	transport.TLSClientConfig = &tls.Config{RootCAs: pool}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}
