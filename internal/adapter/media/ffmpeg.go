package media

// СЛОЙ: adapter. ЗАДАЧА: шаг 15 (feat/video).
// ОТВЕТСТВЕННОСТЬ: VideoRenderer — сборка вертикального ролика через локальный ffmpeg:
// фон (CC0-кадр со склада или встроенный градиент) + ключевое слово крупным текстом +
// озвучка сцен; сцены склеиваются в один mp4.
// РЕАЛИЗУЕТ ПОРТ: VideoRenderer (usecase/interface.go).
// МОЖНО ИМПОРТИРОВАТЬ: context, crypto/sha1, fmt, os, os/exec, path/filepath, strings, internal/domain.
// НЕЛЬЗЯ: импортировать usecase — склад файлов приходит интерфейсом FileStore.
// ГОТОВО, КОГДА: из сцен и аудио собирается вертикальный mp4 на складе; одинаковые
// исходники дают одинаковый адрес ролика (повтор задачи не плодит ролики).

import (
	"context"
	"crypto/sha1"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/microcontent-lab/bot/internal/domain"
)

const (
	// videoWidth, videoHeight — вертикальный формат шортсов.
	videoWidth, videoHeight = 1080, 1920
	// defaultFont — жирный Arial Windows: кириллица есть, для крупного текста хорош.
	defaultFont = `C:\Windows\Fonts\arialbd.ttf`
	// bgGradient — встроенный тёмный фон на случай, когда CC0-кадр ещё не выбран
	// (этап 2 подставит картинку; свой градиент ничьих лицензий не трогает).
	// Размер — строго через «x»: двоеточие внутри фильтра делит настройки.
	bgGradient = "gradients=s=%dx%d:c0=0x101826:c1=0x1D2B44"
)

// FileStore — склад файлов рядом с рендером: читает фон и озвучку, кладёт готовый ролик.
// Совпадает с методами BlobStorage, но объявлен здесь, чтобы адаптер не импортировал usecase.
type FileStore interface {
	// Get читает файл по ключу; если нет — domain.ErrNotFound.
	Get(ctx context.Context, key string) ([]byte, error)
	// Put кладёт файл под ключом key.
	Put(ctx context.Context, key string, data []byte, contentType string) error
}

// FFmpeg — собирает ролики через локальный ffmpeg.
type FFmpeg struct {
	bin   string // путь к ffmpeg; «ffmpeg» = искать в PATH
	font  string // файл шрифта для крупного текста
	blobs FileStore
}

// NewFFmpeg собирает рендерер: bin пустой = «ffmpeg» из PATH, font пустой = Arial Bold
// Windows. ffmpeg или шрифт не нашлись — ошибка на старте, а не посреди конвейера.
func NewFFmpeg(bin, font string, blobs FileStore) (*FFmpeg, error) {
	if bin == "" {
		bin = "ffmpeg"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return nil, fmt.Errorf("ffmpeg не найден (%s): %w — установи его, см. README «Ролик»", bin, err)
	}
	if font == "" {
		font = defaultFont
	}
	if _, err := os.Stat(font); err != nil {
		return nil, fmt.Errorf("шрифт для субтитров не найден (%s): %w", font, err)
	}
	return &FFmpeg{bin: bin, font: font, blobs: blobs}, nil
}

// Render склеивает вертикальный mp4: audioKeys[i] озвучивает Scenes[i], bgKey —
// статичный фон (пустой = встроенный градиент). Возвращает ключ ролика на складе.
func (r *FFmpeg) Render(ctx context.Context, script domain.Script, bgKey string, audioKeys []string) (string, error) {
	if len(script.Scenes) == 0 {
		return "", domain.NewValidation("ролик без сцен", domain.ErrBadScript)
	}
	if len(audioKeys) != len(script.Scenes) {
		return "", domain.NewValidation(
			fmt.Sprintf("аудио %d штук на %d сцен — не сходится", len(audioKeys), len(script.Scenes)), nil)
	}

	work, err := os.MkdirTemp("", "bot-video-*")
	if err != nil {
		return "", fmt.Errorf("не могу создать рабочую папку: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }() // рабочие файлы одноразовые — сносим всё

	bg, err := r.bgArgs(ctx, bgKey, work)
	if err != nil {
		return "", err
	}

	// Каждая сцена — свой кусок: фон + ключевое слово + своя озвучка.
	var list strings.Builder
	for i, scene := range script.Scenes {
		wav, err := r.blobs.Get(ctx, audioKeys[i])
		if err != nil {
			return "", err // склад упал — UpstreamError, попытку повторим
		}
		wavFile := fmt.Sprintf("scene-%d.wav", i+1)
		if err := os.WriteFile(filepath.Join(work, wavFile), wav, 0o644); err != nil {
			return "", fmt.Errorf("не могу записать озвучку сцены %d: %w", i+1, err)
		}
		// Ключевое слово — в файл: так ffmpeg не путается в кавычках и двоеточиях.
		kwFile := fmt.Sprintf("kw-%d.txt", i+1)
		if err := os.WriteFile(filepath.Join(work, kwFile), []byte(scene.Keyword), 0o644); err != nil {
			return "", fmt.Errorf("не могу записать слово сцены %d: %w", i+1, err)
		}
		if err := r.scene(ctx, work, bg, wavFile, kwFile, len([]rune(scene.Keyword)), i+1); err != nil {
			return "", err
		}
		fmt.Fprintf(&list, "file 'scene-%d.mp4'\n", i+1)
	}
	if err := os.WriteFile(filepath.Join(work, "list.txt"), []byte(list.String()), 0o644); err != nil {
		return "", fmt.Errorf("не могу записать список сцен: %w", err)
	}

	// Склейка кусков в один ролик: параметры кодирования у всех одинаковые,
	// поэтому копируем потоками без пересборки — это секунды, не минуты.
	concat := exec.CommandContext(ctx, r.bin,
		"-y", "-f", "concat", "-safe", "0", "-i", "list.txt", "-c", "copy", "out.mp4")
	concat.Dir = work
	if out, err := concat.CombinedOutput(); err != nil {
		return "", domain.NewUpstream("ffmpeg",
			fmt.Errorf("не могу склеить сцены: %w; хвост лога: %s", err, logTail(out)))
	}

	data, err := os.ReadFile(filepath.Join(work, "out.mp4"))
	if err != nil {
		return "", fmt.Errorf("не могу прочитать собранный ролик: %w", err)
	}
	key := videoKey(audioKeys)
	if err := r.blobs.Put(ctx, key, data, "video/mp4"); err != nil {
		return "", err
	}
	return key, nil
}

// bgArgs готовит ввод фона: картинка со склада или встроенный тёмный градиент.
func (r *FFmpeg) bgArgs(ctx context.Context, bgKey, work string) ([]string, error) {
	if bgKey == "" {
		// CC0-кадр подставит этап 2; пока фон свой, нарисованный самим ffmpeg.
		return []string{"-f", "lavfi", "-i", fmt.Sprintf(bgGradient, videoWidth, videoHeight)}, nil
	}
	data, err := r.blobs.Get(ctx, bgKey)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, domain.NewValidation("фон пустой: "+bgKey, nil)
	}
	// Расширение не важно: ffmpeg узнаёт картинку по содержимому.
	if err := os.WriteFile(filepath.Join(work, "bg.img"), data, 0o644); err != nil {
		return nil, fmt.Errorf("не могу записать фон: %w", err)
	}
	return []string{"-loop", "1", "-i", "bg.img"}, nil
}

// scene собирает один кусок ролика: статичный фон + крупное ключевое слово + озвучка.
// Длина куска — длина озвучки (-shortest). Запуск идёт из рабочей папки, поэтому
// имена файлов короткие.
func (r *FFmpeg) scene(ctx context.Context, work string, bg []string, wavFile, kwFile string, kwLen, no int) error {
	cmd := exec.CommandContext(ctx, r.bin, "-y")
	cmd.Dir = work
	cmd.Args = append(cmd.Args, bg...)
	cmd.Args = append(cmd.Args,
		"-i", wavFile,
		"-map", "0:v:0", "-map", "1:a:0",
		"-vf", r.filter(kwFile, kwLen),
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "stillimage",
		"-pix_fmt", "yuv420p", "-r", "30",
		"-c:a", "aac", "-b:a", "160k",
		"-shortest",
		fmt.Sprintf("scene-%d.mp4", no),
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		// В конце вывода ffmpeg живёт причина: баннер в начале не о ней.
		return domain.NewUpstream("ffmpeg",
			fmt.Errorf("не могу собрать сцену %d: %w; хвост лога: %s", no, err, logTail(out)))
	}
	return nil
}

// filter собирает обработку кадра: подрезать фон под вертикаль и нарисовать ключевое
// слово по центру. Длинные слова уменьшаем, чтобы влезали в кадр.
func (r *FFmpeg) filter(kwFile string, kwLen int) string {
	size := 160
	switch {
	case kwLen > 18:
		size = 88
	case kwLen > 14:
		size = 112
	case kwLen > 9:
		size = 136
	}
	return fmt.Sprintf(
		"scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,"+
			"drawtext=fontfile='%s':textfile='%s':fontcolor=white:fontsize=%d:"+
			"borderw=10:bordercolor=black:x=(w-text_w)/2:y=(h-text_h)/2",
		videoWidth, videoHeight, videoWidth, videoHeight,
		filterPath(r.font), filterPath(kwFile), size,
	)
}

// filterPath готовит путь для фильтра ffmpeg: прямые слэши и двоеточие с бэкслэшем.
func filterPath(p string) string {
	p = filepath.ToSlash(p)
	return strings.ReplaceAll(p, ":", `\:`)
}

// logTail выжимает из вывода ffmpeg конец: причина ошибки живёт там, а не в баннере.
func logTail(out []byte) string {
	const keep = 800
	log := strings.TrimSpace(string(out))
	if len(log) > keep {
		log = log[len(log)-keep:]
	}
	return log
}

// videoKey — адрес ролика на складе: одинаковые исходники дают одинаковый адрес,
// поэтому повтор задачи не плодит ролики.
func videoKey(audioKeys []string) string {
	sum := sha1.Sum([]byte(strings.Join(audioKeys, "|")))
	return fmt.Sprintf("video/%x.mp4", sum[:8])
}
