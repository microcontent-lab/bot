package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// allRequired — полный набор обязательных переменных с тестовыми значениями.
var allRequired = map[string]string{
	"DATABASE_DSN":     "postgres://test",
	"REDIS_ADDR":       "localhost:6379",
	"MINIO_ENDPOINT":   "localhost:9000",
	"MINIO_ACCESS_KEY": "key",
	"MINIO_SECRET_KEY": "secret",
	"MINIO_BUCKET":     "bot",
	"TELEGRAM_TOKEN":   "token",
}

// setAll ставит все обязательные переменные, кроме skip; skip гарантирует снятой.
func setAll(t *testing.T, skip string) {
	t.Helper()
	for k, v := range allRequired {
		if k == skip {
			_ = os.Unsetenv(k) // снять намеренно: ошибка здесь не важна для теста
			continue
		}
		t.Setenv(k, v)
	}
}

// TestLoadMissing: без каждой обязательной переменной Load падает и называет её имя.
func TestLoadMissing(t *testing.T) {
	for name := range allRequired {
		t.Run(name, func(t *testing.T) {
			setAll(t, name)
			_, err := Load()
			if err == nil {
				t.Fatalf("ждал ошибку без %s, получил nil", name)
			}
			if !strings.Contains(err.Error(), name) {
				t.Fatalf("ошибка не называет переменную %s: %v", name, err)
			}
		})
	}
}

// TestLoadOK: полный набор переменных даёт заполненный Config и уровень по умолчанию.
func TestLoadOK(t *testing.T) {
	setAll(t, "")
	c, err := Load()
	if err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if c.DatabaseDSN != allRequired["DATABASE_DSN"] {
		t.Fatalf("DSN не тот: %q", c.DatabaseDSN)
	}
	if c.MinIO.Bucket != allRequired["MINIO_BUCKET"] {
		t.Fatalf("bucket не тот: %q", c.MinIO.Bucket)
	}
	if c.LogLevel != "info" {
		t.Fatalf("уровень по умолчанию не info: %q", c.LogLevel)
	}
}

// TestLoadAdminID: ID админа читается числом; пустая переменная даёт 0; мусор — ошибка с именем переменной.
func TestLoadAdminID(t *testing.T) {
	setAll(t, "")
	for raw, want := range map[string]int64{"": 0, "123456789": 123456789} {
		t.Setenv("TELEGRAM_ADMIN_ID", raw)
		c, err := Load()
		if err != nil {
			t.Fatalf("TELEGRAM_ADMIN_ID=%q: не ждал ошибку: %v", raw, err)
		}
		if c.Telegram.AdminID != want {
			t.Fatalf("TELEGRAM_ADMIN_ID=%q: прочитали %d, ждали %d", raw, c.Telegram.AdminID, want)
		}
	}
	for _, raw := range []string{"@username", "-5", "12.5"} {
		t.Setenv("TELEGRAM_ADMIN_ID", raw)
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "TELEGRAM_ADMIN_ID") {
			t.Fatalf("TELEGRAM_ADMIN_ID=%q: ждал ошибку с именем переменной, получили: %v", raw, err)
		}
	}
}

// TestCutLine: разбор строк .env — комментарии, пустые, кавычки, пробелы.
func TestCutLine(t *testing.T) {
	cases := []struct {
		line string
		key  string
		val  string
		ok   bool
	}{
		{line: "KEY=value", key: "KEY", val: "value", ok: true},
		{line: "  KEY = \"value x\" ", key: "KEY", val: "value x", ok: true},
		{line: "# комментарий", ok: false},
		{line: "", ok: false},
		{line: "без знака равно", ok: false},
		{line: "=value", ok: false},
	}
	for _, tc := range cases {
		k, v, ok := cutLine(tc.line)
		if ok != tc.ok || k != tc.key || v != tc.val {
			t.Fatalf("строка %q: получил (%q, %q, %v), ждал (%q, %q, %v)", tc.line, k, v, ok, tc.key, tc.val, tc.ok)
		}
	}
}

// TestReadEnvNoOverride: значение из окружения сильнее значения из файла.
func TestReadEnvNoOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("DATABASE_DSN=from-file\nTEMP_TEST_VAR=from-file\n"), 0o600); err != nil {
		t.Fatalf("не записал тестовый .env: %v", err)
	}
	t.Setenv("DATABASE_DSN", "from-env")
	defer func() { _ = os.Unsetenv("TEMP_TEST_VAR") }() // убрать за собой, ошибка не важна
	if err := readEnv(path); err != nil {
		t.Fatalf("не ждал ошибку: %v", err)
	}
	if got := os.Getenv("DATABASE_DSN"); got != "from-env" {
		t.Fatalf("окружение перетёрто файлом: %q", got)
	}
	if got := os.Getenv("TEMP_TEST_VAR"); got != "from-file" {
		t.Fatalf("новая переменная не подгрузилась: %q", got)
	}
}
