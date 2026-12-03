package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"worthbuying/internal/compare"
)

func TestAccessLinksExpire(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "links.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Truncate(time.Second)
	owner, share, transfer := [32]byte{1}, [32]byte{2}, [32]byte{3}
	if err := db.Create(ctx, owner, now); err != nil {
		t.Fatal(err)
	}
	offer := compare.Offer{Title: "Ноутбук", Price: 3200000, Condition: "used"}
	first, err := db.AddOffer(ctx, owner, now, compare.Laptop, offer, "abcdefghijklmnopqrstuv")
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.AddOffer(ctx, owner, now, compare.Laptop, offer, "abcdefghijklmnopqrstuw")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetPairShare(ctx, owner, share, now, compare.Laptop, first, second, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.SharedPair(ctx, share, now.Add(ShareLifetime-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.SharedPair(ctx, share, now.Add(ShareLifetime)); !errors.Is(err, ErrLink) {
		t.Fatalf("expired share: got %v, want ErrLink", err)
	}

	if err := db.StartTransfer(ctx, owner, transfer, now); err != nil {
		t.Fatal(err)
	}
	for offset, expected := range map[time.Duration]bool{TransferLifetime - time.Second: true, TransferLifetime: false} {
		active, err := db.TransferAvailable(ctx, transfer, now.Add(offset))
		if err != nil || active != expected {
			t.Fatalf("transfer after %v: got %v, %v, want %v", offset, active, err, expected)
		}
	}
	recipient, replacement := [32]byte{4}, [32]byte{5}
	if err := db.Create(ctx, recipient, now); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishTransfer(ctx, recipient, replacement, transfer, now.Add(TransferLifetime)); !errors.Is(err, ErrLink) {
		t.Fatalf("expired transfer: got %v, want ErrLink", err)
	}
}
