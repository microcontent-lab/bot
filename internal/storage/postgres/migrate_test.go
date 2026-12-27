package postgres

// Миграции: файлы читаются из программы; применение и откат проверяются на настоящем Postgres.

import (
	"context"
	"testing"
)

// TestLoad: вшитые миграции читаются, идут по порядку версий и у каждой есть SQL «вперёд».
func TestLoad(t *testing.T) {
	all, err := load()
	if err != nil {
		t.Fatalf("не могу прочитать миграции: %v", err)
	}
	if len(all) == 0 {
		t.Fatal("вшитых миграций не найдено")
	}
	for i, m := range all {
		if m.up == "" {
			t.Fatalf("у миграции %s пустой SQL", m.version)
		}
		if i > 0 && all[i-1].version >= m.version {
			t.Fatalf("миграции не по порядку: %s перед %s", all[i-1].version, m.version)
		}
	}
}

// TestMigrateUpTwice: повторный up ничего не применяет — таблица применённых помнит первый.
func TestMigrateUpTwice(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	all, err := load()
	if err != nil {
		t.Fatalf("не могу прочитать миграции: %v", err)
	}

	done, err := MigrateUp(ctx, pool)
	if err != nil || len(done) != len(all) {
		t.Fatalf("первый up применил %v, ждали %d штук; ошибка: %v", done, len(all), err)
	}
	again, err := MigrateUp(ctx, pool)
	if err != nil || len(again) != 0 {
		t.Fatalf("второй up применил %v, ждали пусто; ошибка: %v", again, err)
	}
}

// TestMigrateDown: без числа откатывается одна последняя, дальше — до конца, и up снова работает.
func TestMigrateDown(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	all, err := load()
	if err != nil {
		t.Fatalf("не могу прочитать миграции: %v", err)
	}
	if _, err := MigrateUp(ctx, pool); err != nil {
		t.Fatalf("up не удался: %v", err)
	}
	last := all[len(all)-1].version

	one, err := MigrateDown(ctx, pool, 0)
	if err != nil || len(one) != 1 || one[0] != last {
		t.Fatalf("откат без числа вернул %v, ждали [%s]; ошибка: %v", one, last, err)
	}
	rest, err := MigrateDown(ctx, pool, len(all))
	if err != nil || len(rest) != len(all)-1 {
		t.Fatalf("откат до конца вернул %v, ждали %d штук; ошибка: %v", rest, len(all)-1, err)
	}
	if _, err := pool.Exec(ctx, "SELECT 1 FROM items LIMIT 1"); err == nil {
		t.Fatal("после отката до конца таблица items должна исчезнуть")
	}
	again, err := MigrateUp(ctx, pool)
	if err != nil || len(again) != len(all) {
		t.Fatalf("up после отката применил %v, ждали %d штук; ошибка: %v", again, len(all), err)
	}
}
