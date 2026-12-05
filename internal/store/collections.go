package store

import (
	"context"
	"time"

	"worthbuying/internal/compare"
)

type CollectionSummary struct {
	Category compare.Category
	Count    int
	Finalist string
}

func (s *Store) CollectionSummaries(ctx context.Context, hash [32]byte, now time.Time) ([]CollectionSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT comparisons.category, count(offers.id),
		       coalesce(max(CASE WHEN offers.finalist = 1 THEN offers.title END), '')
		FROM owners
		JOIN comparisons ON comparisons.owner_id = owners.id
		JOIN offers ON offers.comparison_id = comparisons.id
		WHERE owners.owner_hash = ? AND owners.expires_at > ?
		GROUP BY comparisons.id ORDER BY comparisons.category`,
		hash[:], now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []CollectionSummary
	for rows.Next() {
		var summary CollectionSummary
		if err := rows.Scan(&summary.Category, &summary.Count, &summary.Finalist); err != nil {
			return nil, err
		}
		result = append(result, summary)
	}
	return result, rows.Err()
}
