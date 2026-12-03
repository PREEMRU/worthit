package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"worthbuying/internal/compare"
)

func TestSessionLifetime(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "sessions.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Truncate(time.Second)
	hash := [32]byte{1}
	draft, err := db.Create(ctx, hash, now)
	if err != nil {
		t.Fatal(err)
	}
	savedAt := now.Add(SessionLifetime - time.Hour)
	if err := db.SetBudget(ctx, hash, savedAt, 3_000_000, draft.Version); err != nil {
		t.Fatal(err)
	}
	found, err := db.Load(ctx, hash, savedAt.Add(SessionLifetime-time.Second))
	if err != nil || found.Budget != 3_000_000 {
		t.Fatalf("renewed session: budget %d, error %v", found.Budget, err)
	}
	if _, err := db.Load(ctx, hash, savedAt.Add(SessionLifetime)); !errors.Is(err, ErrSession) {
		t.Fatalf("expired session: got %v, want ErrSession", err)
	}
}

func TestUpgradeOffersFromVersionOne(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "upgrade.sqlite")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { old.Close() })
	if _, err := old.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY) STRICT`); err != nil {
		t.Fatal(err)
	}
	if err := applyMigration(ctx, old, "001_init.sql"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	hash := [32]byte{1}
	if _, err := old.ExecContext(ctx, `
		INSERT INTO comparisons(id, owner_hash, budget_kop, version, expires_at) VALUES (9, ?, 3000000, 3, ?);
	`, hash[:], now.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `
		INSERT INTO offers(id, comparison_id, title, price_kop, condition, create_key, version)
		VALUES (11, 9, 'HP Victus 15', 2900000, 'used', 'abcdefghijklmnopqrstuv', 5)
	`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	saved, err := db.Load(ctx, hash, now)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != 9 || saved.Budget != 3_000_000 || saved.Version != 3 || len(saved.Offers) != 1 {
		t.Fatalf("comparison changed in migration: %+v", saved)
	}
	offer := saved.Offers[0]
	if offer.ID != 11 || offer.Title != "HP Victus 15" || offer.Price != 2_900_000 ||
		offer.Condition != "used" || offer.Version != 5 || offer.SourceURL != "" || offer.ExtraCost != nil || offer.ExtraNote != "" {
		t.Fatalf("offer changed in migration: %+v", offer)
	}
}

func TestUpgradePreservesVersionTwoComparisons(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "version-two.sqlite")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { old.Close() })
	if _, err := old.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY) STRICT`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"001_init.sql", "002_offer_details.sql"} {
		if err := applyMigration(ctx, old, name); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Truncate(time.Second)
	first, second, expired := [32]byte{1}, [32]byte{2}, [32]byte{3}
	if _, err := old.ExecContext(ctx, `
		INSERT INTO comparisons(id, owner_hash, budget_kop, version, expires_at) VALUES
		  (9, ?, 3000000, 4, ?), (12, ?, NULL, 1, ?), (16, ?, NULL, 1, ?)
	`, first[:], now.Add(time.Hour).Unix(), second[:], now.Add(time.Hour).Unix(), expired[:], now.Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `
		INSERT INTO offers(id, comparison_id, title, condition, price_kop, create_key,
		                   version, source_url, extra_cost_kop, extra_note) VALUES
		  (11, 9, 'Новый ноутбук', 'new', 3000000, 'abcdefghijklmnopqrstuv',
		       5, 'https://example.test/first', 0, 'Зарядка включена'),
		  (13, 9, 'Б/у ноутбук', 'used', 2900000, 'abcdefghijklmnopqrstuw',
		       2, 'https://example.test/second', NULL, NULL),
		  (16, 12, 'Вариант другого владельца', 'new', 4500000, 'abcdefghijklmnopqrstuv',
		       1, NULL, NULL, NULL),
		  (30, 9, 'Удалённый вариант', 'new', 2900000, 'abcdefghijklmnopqrstux',
		       1, NULL, NULL, NULL);
		DELETE FROM offers WHERE id = 30;
	`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	zero := int64(0)
	want := Comparison{
		ID: 9, Budget: 3000000, Version: 4,
		Offers: []compare.Offer{
			{ID: 11, Title: "Новый ноутбук", Condition: "new", Price: 3000000, Version: 5,
				SourceURL: "https://example.test/first", ExtraCost: &zero, ExtraNote: "Зарядка включена"},
			{ID: 13, Title: "Б/у ноутбук", Condition: "used", Price: 2900000, Version: 2,
				SourceURL: "https://example.test/second"},
		},
	}
	if got, err := db.Load(ctx, first, now); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("first comparison: got %+v, want %+v, error %v", got, want, err)
	}
	if got, err := db.Load(ctx, second, now); err != nil || got.Budget != 0 ||
		len(got.Offers) != 1 || got.Offers[0].ID != 16 {
		t.Fatalf("second comparison: got %+v, error %v", got, err)
	}
	if _, err := db.Load(ctx, expired, now); !errors.Is(err, ErrSession) {
		t.Fatalf("expired comparison: got %v, want ErrSession", err)
	}
	offer := compare.Offer{Title: "Добавленный вариант", Condition: "used", Price: 2800000}
	if id, err := db.AddOffer(ctx, first, now, offer, "abcdefghijklmnopqrstuy"); err != nil || id <= 30 {
		t.Fatalf("new offer: got id %d, want greater than 30, error %v", id, err)
	}
}
