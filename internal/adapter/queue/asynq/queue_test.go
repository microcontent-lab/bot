package asynq

// Очередь на настоящем Redis (make test-queue): постановщик → Redis → исполнитель → обработчик.
// Без TEST_REDIS_ADDR тест с Redis пропускается.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/microcontent-lab/bot/internal/delivery/tasks"
	"github.com/microcontent-lab/bot/internal/domain"
)

// TestWorkerTakesTask: воркер берёт задачу из очереди и вызывает работу с ID карточки.
func TestWorkerTakesTask(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR не задан — тесту очереди нужен Redis из compose: make test-queue")
	}
	if err := Ping(addr); err != nil {
		t.Fatal(err)
	}

	// Своя очередь на этот запуск: не мешаем рабочей очереди и другим тестам.
	queue := fmt.Sprintf("test-%d", time.Now().UnixNano())
	client := NewClient(addr)
	t.Cleanup(func() { _ = client.Close() })

	got := make(chan int64, 1)
	work := &tasks.ProcessHandler{
		Process: func(_ context.Context, itemID int64) error {
			got <- itemID
			return nil
		},
	}
	server := NewServer(addr, queue)
	if err := server.Start(tasks.NewMux(work)); err != nil {
		t.Fatalf("воркер не запустился: %v", err)
	}
	t.Cleanup(server.Shutdown)

	if err := NewEnqueuer(client, queue).EnqueueProcess(context.Background(), 42); err != nil {
		t.Fatalf("не могу поставить задачу: %v", err)
	}
	select {
	case id := <-got:
		if id != 42 {
			t.Fatalf("воркер взял ID карточки %d, ждали 42", id)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("воркер не взял задачу за 15 секунд")
	}
}

// TestEnqueueDeadRedis: недоступный Redis даёт UpstreamError — попытку можно повторить.
// Redis на этом порту нет, подключение отклоняется сразу.
func TestEnqueueDeadRedis(t *testing.T) {
	const dead = "127.0.0.1:59999"
	client := NewClient(dead)
	t.Cleanup(func() { _ = client.Close() })

	err := NewEnqueuer(client, "test").EnqueueProcess(context.Background(), 1)
	var up *domain.UpstreamError
	if !errors.As(err, &up) {
		t.Fatalf("ждали UpstreamError, получили: %v", err)
	}
	if !domain.IsRetryable(err) {
		t.Fatal("ошибка Redis должна быть retryable")
	}
}
