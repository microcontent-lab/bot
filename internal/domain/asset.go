package domain

// СЛОЙ: domain (ядро). ЗАДАЧА: шаг 7 (feat/domain).
// ОТВЕТСТВЕННОСТЬ: сущность Asset и виды AssetKind (файлы в хранилище).
// МОЖНО ИМПОРТИРОВАТЬ: только stdlib (time).
// НЕЛЬЗЯ: импортировать internal/ и внешние пакеты.
// ГОТОВО, КОГДА: Asset + AssetKind объявлены без внешних зависимостей.

import (
	"strings"
	"time"
)

// AssetKind — вид файла в хранилище.
type AssetKind string

// Виды файлов: обложка, карточка, озвучка, ролик.
const (
	KindCover AssetKind = "cover"
	KindCard  AssetKind = "card"
	KindAudio AssetKind = "audio"
	KindVideo AssetKind = "video"
)

// knownKinds — все разрешённые виды; NewAsset проверяет по этому списку.
var knownKinds = map[AssetKind]bool{
	KindCover: true,
	KindCard:  true,
	KindAudio: true,
	KindVideo: true,
}

// Asset — файл в хранилище, привязанный к карточке.
type Asset struct {
	ID        int64
	ItemID    int64     // чья это деталь
	Kind      AssetKind // обложка / карточка / озвучка / ролик
	BlobKey   string    // адрес файла в хранилище
	CreatedAt time.Time
}

// NewAsset собирает файл-деталь и проверяет: вид известен, адрес файла не пуст.
func NewAsset(itemID int64, kind AssetKind, blobKey string) (Asset, error) {
	if !knownKinds[kind] {
		return Asset{}, NewValidation("неизвестный вид файла: "+string(kind), nil)
	}
	if strings.TrimSpace(blobKey) == "" {
		return Asset{}, NewValidation("пустой адрес файла в хранилище", nil)
	}
	return Asset{ItemID: itemID, Kind: kind, BlobKey: blobKey, CreatedAt: time.Now()}, nil
}
