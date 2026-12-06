package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"worthbuying/internal/compare"
)

func TestDesktopMigrationKeepsExistingCollections(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.sqlite")
	old := legacyDatabase(t, path, "001_init.sql", "002_offer_details.sql", "003_categories.sql",
		"004_personal_minimum.sql", "005_negotiation_status.sql", "006_purchase_followup.sql")
	now := time.Now()
	hash := [32]byte{1}
	if _, err := old.Exec(`
		INSERT INTO owners VALUES (1, ?, ?);
		INSERT INTO comparisons(id, owner_id, category, budget_kop, version, minimum_metric, minimum_value)
		VALUES (1, 1, 'laptop', 3500000, 3, 'ram', 16), (2, 1, 'phone', 2500000, 2, NULL, NULL);
		INSERT INTO offers(id, comparison_id, title, condition, price_kop, create_key, negotiation_status, finalist)
		VALUES (11, 1, 'Первый ноутбук', 'used', 3000000, 'abcdefghijklmnopqrstuv', 'replied', 1),
		       (12, 1, 'Второй ноутбук', 'new', 3300000, 'abcdefghijklmnopqrstuw', '', 0),
		       (13, 2, 'Смартфон', 'new', 2500000, 'abcdefghijklmnopqrstuv', '', 0);
		INSERT INTO laptop_specs(offer_id, cpu) VALUES (11, 'Intel Core i5');
		INSERT INTO phone_specs(offer_id, storage_gb) VALUES (13, 128);
		INSERT INTO offer_prices(offer_id, price_kop) VALUES (11, 3000000);
		INSERT INTO pair_shares(token_hash, offer_a, offer_b, reverse_order, expires_at) VALUES (zeroblob(32), 11, 12, 0, (SELECT expires_at FROM owners WHERE id=1));
	`, hash[:], now.Add(time.Hour).Unix()); err != nil {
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
	laptop, err := db.Load(ctx, hash, now, compare.Laptop)
	if err != nil || len(laptop.Offers) != 2 || laptop.Version != 3 || laptop.Minimum == nil ||
		!laptop.Offers[0].Finalist || laptop.Offers[0].NegotiationStatus != "replied" || laptop.Offers[0].Laptop == nil ||
		laptop.Offers[0].Laptop.CPU != "Intel Core i5" {
		t.Fatalf("old laptop list changed: %+v, %v", laptop, err)
	}
	phone, err := db.Load(ctx, hash, now, compare.Phone)
	if err != nil || len(phone.Offers) != 1 || phone.Offers[0].Phone == nil || phone.Offers[0].Phone.StorageGB == nil ||
		*phone.Offers[0].Phone.StorageGB != 128 {
		t.Fatalf("old phone list changed: %+v, %v", phone, err)
	}
	if _, history, err := db.PriceHistory(ctx, hash, now, compare.Laptop, 11, 0); err != nil || len(history) != 1 {
		t.Fatalf("price history changed: %+v, %v", history, err)
	}
	if _, shared, err := db.SharedPair(ctx, [32]byte{}, now); err != nil || len(shared) != 2 {
		t.Fatalf("shared pair changed: %+v, %v", shared, err)
	}
	if err := db.SetBudget(ctx, hash, now, compare.PC, 10000000, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteOffer(ctx, hash, now, compare.Laptop, 11, 1); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.db.QueryRow("SELECT count(*) FROM offer_prices WHERE offer_id=11").Scan(&count); err != nil || count != 0 {
		t.Fatalf("foreign-key cascade after migration: %d rows, %v", count, err)
	}
}

func TestPCCompatibilityMigrationKeepsBuild(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pc-v7.sqlite")
	old := legacyDatabase(t, path, "001_init.sql", "002_offer_details.sql", "003_categories.sql",
		"004_personal_minimum.sql", "005_negotiation_status.sql", "006_purchase_followup.sql", "007_desktop.sql")
	now := time.Now()
	hash := [32]byte{8}
	if _, err := old.Exec(`
		INSERT INTO owners VALUES (1, ?, ?);
		INSERT INTO comparisons(id, owner_id, category, budget_kop) VALUES (1, 1, 'pc', 5000000);
		INSERT INTO offers(id, comparison_id, title, condition, price_kop, create_key)
		VALUES (1, 1, 'Моя сборка', 'new', 4500000, 'abcdefghijklmnopqrstuv');
		INSERT INTO pc_specs(offer_id, own_build, cpu, gpu, ram_gb, storage_gb, ram_model, storage_model, motherboard, psu, pc_case, cooler, part_prices)
		VALUES (1, 1, 'Ryzen 5 5600', '', 32, 1000, 'Kingston', 'WD Blue', 'B550', '650 W', 'Fractal', '', '[1200000,800000,400000,400000,1000000,400000,300000,null]');
	`, hash[:], now.Add(time.Hour).Unix()); err != nil {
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
	current, err := db.Load(ctx, hash, now, compare.PC)
	if err != nil || len(current.Offers) != 1 || current.Budget != 5000000 {
		t.Fatalf("previous build missing: %+v, %v", current, err)
	}
	offer := current.Offers[0]
	if !offer.IsBuild() || offer.Price != 4500000 || offer.PC.Prices[0] == nil || *offer.PC.Prices[0] != 1200000 {
		t.Fatalf("previous build changed: %+v", offer)
	}
	for _, check := range offer.PC.CompatibilityChecks() {
		if check.State != "unknown" {
			t.Fatalf("migration inferred unknown compatibility: %+v", check)
		}
	}
}
