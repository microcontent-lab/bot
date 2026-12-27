package httpx

// СЛОЙ: pkg. ЗАДАЧА: шаг 11 (feat/ingest).
// ОТВЕТСТВЕННОСТЬ: общий http.Client с таймаутом и опциональным прокси (для fetcher/ai/telegram).
// МОЖНО ИМПОРТИРОВАТЬ: fmt, net/http, net/url, time.
// НЕЛЬЗЯ: импортировать доменные слои.
// ГОТОВО, КОГДА: прокси подставляется из config, иначе — прямое соединение.

import (
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// NewClient собирает HTTP-клиент с общим таймаутом. proxyURL пустой — прямое соединение
// (системные настройки прокси игнорируются: российские сервисы должны ходить напрямую),
// иначе все запросы идут через прокси (http, https или socks5).
func NewClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return nil, fmt.Errorf("прокси «%s» не разбирается как адрес: %w", proxyURL, err)
		}
		if u.Host == "" {
			return nil, fmt.Errorf("в прокси «%s» нет адреса — ожидается вида http://127.0.0.1:ПОРТ", proxyURL)
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}
