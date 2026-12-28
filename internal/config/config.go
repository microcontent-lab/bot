package config

// СЛОЙ: config. ЗАДАЧА: шаг 5; шаг 11 добавил ID админа Telegram, шаг 14 — адрес озвучки.
// ОТВЕТСТВЕННОСТЬ: чтение .env и окружения, валидация обязательных значений, ProxyURL по адаптерам (Telegram/YouTube).
// МОЖНО ИМПОРТИРОВАТЬ: bufio, fmt, os, strconv, strings.
// НЕЛЬЗЯ: импортировать domain/usecase/adapter.
// ГОТОВО, КОГДА: отсутствие обязательного ключа даёт понятную ошибку на старте.

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config — все настройки сервиса, собранные из переменных окружения.
type Config struct {
	DatabaseDSN string
	RedisAddr   string
	LogLevel    string
	MinIO       MinIO
	Telegram    Telegram
	YouTube     YouTube
	GigaChat    GigaChat
	Voice       Voice
	FFmpeg      FFmpeg
}

// MinIO — подключение к объектному хранилищу медиа.
type MinIO struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
}

// Telegram — токен админ-бота, числовой ID админа и необязательный прокси.
type Telegram struct {
	Token    string
	AdminID  int64 // числовой ID админа в Telegram; 0 — не задан, тогда бот никого не считает админом
	ProxyURL string
}

// YouTube — прокси для скачивания (YouTube из РФ напрямую недоступен).
type YouTube struct {
	ProxyURL string
}

// GigaChat — ключ и область доступа API Сбера для текста и картинок.
type GigaChat struct {
	Key   string
	Scope string // пусто = GIGACHAT_API_PERS (личный кабинет); для B2B — GIGACHAT_API_B2B
}

// Voice — адрес сайдкара озвучки Silero (scripts/voice/serve.py).
type Voice struct {
	URL string // пусто = озвучка не настроена; карточки честно падают на этапе озвучки
}

// FFmpeg — сборка ролика: путь к программе на машине.
type FFmpeg struct {
	Path string // пусто = «ffmpeg» из PATH; winget кладёт глубоко — путь можно задать точно
}

// Load собирает Config: сначала подгружает .env, затем читает окружение.
func Load() (*Config, error) {
	if err := readEnv(".env"); err != nil {
		return nil, err
	}
	adminID, err := parseID("TELEGRAM_ADMIN_ID")
	if err != nil {
		return nil, err
	}
	c := &Config{
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
		RedisAddr:   os.Getenv("REDIS_ADDR"),
		LogLevel:    orDefault(os.Getenv("LOG_LEVEL"), "info"),
		MinIO: MinIO{
			Endpoint:  os.Getenv("MINIO_ENDPOINT"),
			AccessKey: os.Getenv("MINIO_ACCESS_KEY"),
			SecretKey: os.Getenv("MINIO_SECRET_KEY"),
			Bucket:    os.Getenv("MINIO_BUCKET"),
		},
		Telegram: Telegram{
			Token:    os.Getenv("TELEGRAM_TOKEN"),
			AdminID:  adminID,
			ProxyURL: os.Getenv("TELEGRAM_PROXY_URL"),
		},
		YouTube:  YouTube{ProxyURL: os.Getenv("YOUTUBE_PROXY_URL")},
		GigaChat: GigaChat{Key: os.Getenv("GIGACHAT_KEY"), Scope: os.Getenv("GIGACHAT_SCOPE")},
		Voice:    Voice{URL: os.Getenv("VOICE_URL")},
		FFmpeg:   FFmpeg{Path: os.Getenv("FFMPEG_PATH")},
	}
	if err := c.check(); err != nil {
		return nil, err
	}
	return c, nil
}

// readEnv подгружает пары KEY=VALUE из файла в окружение, не перетирая уже заданные.
func readEnv(path string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil // файла нет — не ошибка: переменные могли задать снаружи
	}
	if err != nil {
		return fmt.Errorf("не могу открыть %s: %w", path, err)
	}
	defer func() { _ = f.Close() }() // при чтении ошибка закрытия не влияет на результат
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, val, ok := cutLine(sc.Text())
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, val); err != nil {
			return fmt.Errorf("не могу поставить %s: %w", key, err)
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("не могу прочитать %s: %w", path, err)
	}
	return nil
}

// cutLine достаёт KEY и VALUE из строки .env; false — для комментариев, пустых и битых строк.
func cutLine(line string) (key, val string, ok bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", "", false
	}
	k, v, found := strings.Cut(s, "=")
	if !found {
		return "", "", false
	}
	k = strings.TrimSpace(k)
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

// check требует наличия обязательных переменных и называет недостающую по имени.
func (c *Config) check() error {
	required := []string{
		"DATABASE_DSN", "REDIS_ADDR",
		"MINIO_ENDPOINT", "MINIO_ACCESS_KEY", "MINIO_SECRET_KEY", "MINIO_BUCKET",
		"TELEGRAM_TOKEN",
	}
	for _, name := range required {
		if os.Getenv(name) == "" {
			return fmt.Errorf("нет обязательной переменной %s: задай её в .env или в окружении", name)
		}
	}
	return nil
}

// orDefault возвращает def, если val пустая.
func orDefault(val, def string) string {
	if val == "" {
		return def
	}
	return val
}

// parseID читает неотрицательное целое из переменной: пустая даёт 0, мусор — понятную ошибку.
func parseID(name string) (int64, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, fmt.Errorf("переменная %s должна быть целым числом, получено %q", name, raw)
	}
	return id, nil
}
