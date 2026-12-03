package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"worthbuying/internal/compare"
)

func (s *Store) SetFinalist(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, id, expected int64, selected bool) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		var exists bool
		var current int64
		err := tx.QueryRowContext(ctx, `
			SELECT EXISTS(SELECT 1 FROM offers WHERE id = ? AND comparison_id = ?),
			       coalesce((SELECT id FROM offers WHERE comparison_id = ? AND finalist = 1), 0)`,
			id, comparison.ID, comparison.ID).Scan(&exists, &current)
		if err != nil {
			return err
		}
		if !exists {
			return ErrOffer
		}
		if (current == id) == selected {
			return nil
		}
		if current != expected {
			return ErrStale
		}
		if _, err := tx.ExecContext(ctx, `UPDATE offers SET finalist = 0 WHERE comparison_id = ? AND finalist = 1`, comparison.ID); err != nil {
			return err
		}
		if selected {
			_, err = tx.ExecContext(ctx, `UPDATE offers SET finalist = 1 WHERE comparison_id = ? AND id = ?`, comparison.ID, id)
		}
		return err
	})
}

func (s *Store) SetInspectionNote(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, id int64, note string, version int64) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		var current string
		var currentVersion int64
		err := tx.QueryRowContext(ctx, `SELECT inspection_note, version FROM offers WHERE id = ? AND comparison_id = ?`,
			id, comparison.ID).Scan(&current, &currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOffer
		}
		if err != nil || current == note {
			return err
		}
		if currentVersion != version {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE offers SET inspection_note = ?, version = version + 1 WHERE id = ? AND comparison_id = ?`,
			note, id, comparison.ID)
		return err
	})
}

func recordPrice(ctx context.Context, tx *sql.Tx, id, price int64, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO offer_prices(offer_id, price_kop, recorded_at) VALUES (?, ?, ?)`, id, price, now.Unix())
	return err
}

type PriceRecord struct {
	ID, Price  int64
	RecordedAt sql.NullInt64
}

func (p PriceRecord) Date() string {
	if !p.RecordedAt.Valid {
		return "Цена на момент включения истории"
	}
	return time.Unix(p.RecordedAt.Int64, 0).UTC().Format("02.01.2006 15:04 UTC")
}

const PricePageSize = 25

func (s *Store) PriceHistory(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, id, before int64) (string, []PriceRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	_, comparison, err := lookup(ctx, tx, hash, now, category)
	if err != nil {
		return "", nil, err
	}
	var title string
	err = tx.QueryRowContext(ctx, `SELECT title FROM offers WHERE id = ? AND comparison_id = ?`, id, comparison.ID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrOffer
	}
	if err != nil {
		return "", nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, price_kop, recorded_at FROM offer_prices
		WHERE offer_id = ? AND (? = 0 OR id < ?) ORDER BY id DESC LIMIT ?`, id, before, before, PricePageSize+1)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	var records []PriceRecord
	for rows.Next() {
		var record PriceRecord
		if err := rows.Scan(&record.ID, &record.Price, &record.RecordedAt); err != nil {
			return "", nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	return title, records, tx.Commit()
}
