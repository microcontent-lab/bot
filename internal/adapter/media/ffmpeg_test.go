package media

// Тест сборки ролика на настоящем ffmpeg: две сцены со встроенным фоном и тишиной
// вместо озвучки. Нет ffmpeg или шрифта — тест пропускается с подсказкой.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/microcontent-lab/bot/internal/domain"
)

// orEnv — значение переменной или значение по умолчанию.
func orEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// fakeStore — склад в памяти для теста рендера.
type fakeStore struct {
	files map[string][]byte
}

// newFakeStore даёт пустой склад.
func newFakeStore() *fakeStore {
	return &fakeStore{files: map[string][]byte{}}
}

// Put запоминает файл.
func (f *fakeStore) Put(_ context.Context, key string, data []byte, _ string) error {
	f.files[key] = append([]byte(nil), data...)
	return nil
}

// Get возвращает файл по ключу.
func (f *fakeStore) Get(_ context.Context, key string) ([]byte, error) {
	data, ok := f.files[key]
	if !ok {
		return nil, fmt.Errorf("файл %s: %w", key, domain.ErrNotFound)
	}
	return append([]byte(nil), data...), nil
}

// genSilence гоняет через ffmpeg тишину заданной длины — настоящая WAV-дорожка без записи файлов.
func genSilence(t *testing.T, bin, seconds string) []byte {
	t.Helper()
	cmd := exec.Command(bin,
		"-f", "lavfi", "-i", "anullsrc=r=24000:cl=mono",
		"-t", seconds, "-f", "wav", "pipe:1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("не могу сделать тихую дорожку: %v", err)
	}
	return out
}

// TestFFmpegRender: две сцены склеиваются в mp4; ключ детерминированный, файл честный.
func TestFFmpegRender(t *testing.T) {
	bin := orEnv("TEST_FFMPEG_PATH", "ffmpeg")
	if _, err := exec.LookPath(bin); err != nil {
		t.Skip("ffmpeg не найден — тесту нужен ffmpeg, см. README «Ролик»")
	}
	blobs := newFakeStore()
	r, err := NewFFmpeg(bin, "", blobs)
	if err != nil {
		t.Skipf("ffmpeg или шрифт недоступны: %v", err)
	}
	ctx := context.Background()

	keys := make([]string, 2)
	for i := range keys {
		keys[i] = fmt.Sprintf("audio/9/%02d.wav", i+1)
		if err := blobs.Put(ctx, keys[i], genSilence(t, bin, "0.3"), "audio/wav"); err != nil {
			t.Fatalf("не ждал ошибку: %v", err)
		}
	}
	script, err := domain.NewScript([]domain.Scene{
		{No: 1, Text: "Всё началось с вопроса.", Keyword: "небо"},
		{No: 2, Text: "Потом появился ответ.", Keyword: "свет и вода"},
	})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	key, err := r.Render(ctx, script, "", keys)
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if !strings.HasPrefix(key, "video/") {
		t.Fatalf("ключ ролика %q, ждал video/...", key)
	}
	data, err := blobs.Get(ctx, key)
	if err != nil {
		t.Fatalf("ролик не положился на склад: %v", err)
	}
	if len(data) < 5000 {
		t.Fatalf("ролик подозрительно мал: %d байт", len(data))
	}
	// mp4 начинается с «типовой коробки» ftyp — верный признак честного файла.
	if got := string(data[4:8]); got != "ftyp" {
		t.Fatalf("ролик не похож на mp4: байты 4–8 = %q, ждали ftyp", got)
	}

	// Тот же набор исходников — тот же адрес ролика.
	again, err := r.Render(ctx, script, "", keys)
	if err != nil || again != key {
		t.Fatalf("повторный рендер дал другой ключ: %q (был %q), ошибка %v", again, key, err)
	}
}

// TestFFmpegMismatch: аудио не по числу сцен — плохие данные, не повторяем.
func TestFFmpegMismatch(t *testing.T) {
	bin := orEnv("TEST_FFMPEG_PATH", "ffmpeg")
	if _, err := exec.LookPath(bin); err != nil {
		t.Skip("ffmpeg не найден — тесту нужен ffmpeg, см. README «Ролик»")
	}
	r, err := NewFFmpeg(bin, "", newFakeStore())
	if err != nil {
		t.Skipf("ffmpeg или шрифт недоступны: %v", err)
	}
	script, err := domain.NewScript([]domain.Scene{
		{No: 1, Text: "фраза", Keyword: "слово"},
		{No: 2, Text: "фраза", Keyword: "слово"},
	})
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}

	_, err = r.Render(context.Background(), script, "", []string{"audio/9/01.wav"})
	if err == nil || domain.IsRetryable(err) {
		t.Fatalf("ждал неповторяемую ошибку, получили: %v", err)
	}
	if !strings.Contains(err.Error(), "не сходится") {
		t.Fatalf("ошибка непонятная: %v", err)
	}
}
