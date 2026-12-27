package httpx

// Клиент без сети: таймаут, прямой режим и три вида прокси.

import (
	"net/http"
	"testing"
	"time"
)

// TestNewClient: таймаут подставляется; без прокси — прямое соединение; с прокси — через него.
func TestNewClient(t *testing.T) {
	direct, err := NewClient("", 7*time.Second)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if direct.Timeout != 7*time.Second {
		t.Fatalf("таймаут %v, ждали 7s", direct.Timeout)
	}
	if tr, ok := direct.Transport.(*http.Transport); !ok || tr.Proxy != nil {
		t.Fatalf("без прокси соединение должно быть прямым, Transport: %#v", direct.Transport)
	}

	for _, proxy := range []string{"http://127.0.0.1:7890", "socks5://127.0.0.1:1080"} {
		via, err := NewClient(proxy, time.Second)
		if err != nil {
			t.Fatalf("прокси %q: не ждал ошибку: %v", proxy, err)
		}
		if tr := via.Transport.(*http.Transport); tr.Proxy == nil {
			t.Fatalf("прокси %q не подставился", proxy)
		}
	}
}

// TestNewClientBadProxy: прокси без адреса — понятная ошибка.
func TestNewClientBadProxy(t *testing.T) {
	for _, proxy := range []string{"мусор", "http://"} {
		if _, err := NewClient(proxy, time.Second); err == nil {
			t.Fatalf("прокси %q: ждал ошибку", proxy)
		}
	}
}
