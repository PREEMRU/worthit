package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"worthbuying/internal/compare"
)

func (s *Store) SetNegotiationStatus(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, id int64, status compare.NegotiationStatus, version int64) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		var current compare.NegotiationStatus
		var currentVersion int64
		err := tx.QueryRowContext(ctx, `
			SELECT negotiation_status, version FROM offers WHERE id = ? AND comparison_id = ?
			AND NOT EXISTS (SELECT 1 FROM pc_specs WHERE offer_id = offers.id AND own_build = 1)`,
			id, comparison.ID).Scan(&current, &currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOffer
		}
		if err != nil || current == status {
			return err
		}
		if currentVersion != version {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE offers SET negotiation_status = ?, version = version + 1
			WHERE id = ? AND comparison_id = ?`, status, id, comparison.ID)
		return err
	})
}
