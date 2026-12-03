package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"time"

	"worthbuying/internal/compare"
)

var (
	ErrLink                = errors.New("invalid or expired link")
	ErrTransferEmpty       = errors.New("nothing to transfer")
	ErrTransferDestination = errors.New("destination already has a collection")
)

const (
	ShareLifetime    = 7 * 24 * time.Hour
	TransferLifetime = 10 * time.Minute
)

func (s *Store) SetPairShare(ctx context.Context, owner, token [32]byte, now time.Time, category compare.Category, a, b int64, enabled bool) error {
	return s.save(ctx, owner, now, category, func(tx *sql.Tx, comparison Comparison) error {
		first, second := min(a, b), max(a, b)
		var count int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM offers WHERE comparison_id = ? AND id IN (?, ?)`,
			comparison.ID, first, second).Scan(&count)
		if err != nil {
			return err
		}
		if count != 2 {
			return ErrOffer
		}
		if !enabled {
			_, err = tx.ExecContext(ctx, `DELETE FROM pair_shares WHERE offer_a = ? AND offer_b = ?`, first, second)
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO pair_shares(token_hash, offer_a, offer_b, reverse_order, expires_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(offer_a, offer_b) DO UPDATE SET token_hash = excluded.token_hash, reverse_order = excluded.reverse_order, expires_at = excluded.expires_at
			WHERE pair_shares.token_hash <> excluded.token_hash`,
			token[:], first, second, a > b, now.Add(ShareLifetime).Unix())
		return err
	})
}

func (s *Store) PairShareActive(ctx context.Context, now time.Time, a, b int64) (bool, error) {
	// Call only after both offer IDs have been checked against the owner and category.
	var active bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM pair_shares WHERE offer_a = ? AND offer_b = ? AND expires_at > ?)`,
		min(a, b), max(a, b), now.Unix()).Scan(&active)
	return active, err
}

func (s *Store) SharedPair(ctx context.Context, token [32]byte, now time.Time) (compare.Category, []compare.Offer, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	var category compare.Category
	var comparisonID, a, b int64
	var reversed bool
	err = tx.QueryRowContext(ctx, `
		SELECT comparisons.category, comparisons.id, pair_shares.offer_a, pair_shares.offer_b, pair_shares.reverse_order
		FROM pair_shares
		JOIN offers AS a ON a.id = pair_shares.offer_a
		JOIN offers AS b ON b.id = pair_shares.offer_b AND b.comparison_id = a.comparison_id
		JOIN comparisons ON comparisons.id = a.comparison_id
		JOIN owners ON owners.id = comparisons.owner_id
		WHERE token_hash = ? AND pair_shares.expires_at > ? AND owners.expires_at > ?`,
		token[:], now.Unix(), now.Unix()).Scan(&category, &comparisonID, &a, &b, &reversed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrLink
	}
	if err != nil {
		return "", nil, err
	}
	offers, err := loadOffers(ctx, tx, comparisonID, category, a, b)
	if err != nil {
		return "", nil, err
	}
	if len(offers) != 2 {
		return "", nil, ErrLink
	}
	if reversed {
		offers[0], offers[1] = offers[1], offers[0]
	}
	return category, offers, tx.Commit()
}

func (s *Store) StartTransfer(ctx context.Context, owner, token [32]byte, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ownerID, _, err := lookup(ctx, tx, owner, now, compare.Laptop)
	if err != nil {
		return err
	}
	hasCollection, err := ownerHasData(ctx, tx, ownerID)
	if err != nil {
		return err
	}
	if !hasCollection {
		return ErrTransferEmpty
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO owner_transfers(owner_id, token_hash, expires_at) VALUES (?, ?, ?)
		ON CONFLICT(owner_id) DO UPDATE SET token_hash = excluded.token_hash, expires_at = excluded.expires_at, claimed_hash = NULL`,
		ownerID, token[:], now.Add(TransferLifetime).Unix())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) TransferAvailable(ctx context.Context, token [32]byte, now time.Time) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM owner_transfers JOIN owners ON owners.id = owner_transfers.owner_id
		              WHERE token_hash = ? AND claimed_hash IS NULL AND owner_transfers.expires_at > ? AND owners.expires_at > ?)`,
		token[:], now.Unix(), now.Unix()).Scan(&exists)
	return exists, err
}

func (s *Store) FinishTransfer(ctx context.Context, recipient, replacement, token [32]byte, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sourceID int64
	var claimed []byte
	err = tx.QueryRowContext(ctx, `
		SELECT owner_transfers.owner_id, claimed_hash FROM owner_transfers
		JOIN owners ON owners.id = owner_transfers.owner_id
		WHERE token_hash = ? AND owner_transfers.expires_at > ? AND owners.expires_at > ?`,
		token[:], now.Unix(), now.Unix()).Scan(&sourceID, &claimed)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLink
	}
	if err != nil {
		return err
	}
	if claimed != nil {
		if bytes.Equal(claimed, replacement[:]) {
			return tx.Commit()
		}
		return ErrLink
	}
	destination, _, err := lookup(ctx, tx, recipient, now, compare.Laptop)
	if err != nil {
		return err
	}
	occupied, err := ownerHasData(ctx, tx, destination)
	if err != nil {
		return err
	}
	if destination == sourceID || occupied {
		return ErrTransferDestination
	}
	if _, err := tx.ExecContext(ctx, `UPDATE owners SET owner_hash = ?, expires_at = ? WHERE id = ?`,
		replacement[:], now.Add(SessionLifetime).Unix(), sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE owner_transfers SET claimed_hash = ? WHERE owner_id = ?`, replacement[:], sourceID); err != nil {
		return err
	}
	return tx.Commit()
}

func ownerHasData(ctx context.Context, tx *sql.Tx, ownerID int64) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM comparisons WHERE owner_id = ?
			AND (budget_kop IS NOT NULL OR minimum_metric IS NOT NULL OR
			     EXISTS (SELECT 1 FROM offers WHERE comparison_id = comparisons.id))
		)`, ownerID).Scan(&exists)
	return exists, err
}
