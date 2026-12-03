package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"worthbuying/internal/compare"
)

//go:embed migrations/*.sql
var migrations embed.FS

const SessionLifetime = 90 * 24 * time.Hour

var (
	ErrSession = errors.New("comparison session missing or expired")
	ErrOffer   = errors.New("offer not found")
	ErrStale   = errors.New("stale form")
)

type Store struct {
	db *sql.DB
}

type Comparison struct {
	ID      int64
	Budget  int64 // Zero indicates that no budget has been set.
	Version int64
	Offers  []compare.Offer
}

func Open(ctx context.Context, path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute)}
	pragmas := url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(5000)"}}
	dsn.RawQuery = pragmas.Encode()
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY) STRICT`)
	if err != nil {
		return fmt.Errorf("open migration history: %w", err)
	}
	files, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	for _, file := range files {
		err := applyMigration(ctx, db, file.Name())
		if err != nil {
			return fmt.Errorf("migration %s: %w", file.Name(), err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, name string) error {
	prefix, _, _ := strings.Cut(name, "_")
	version, err := strconv.Atoi(prefix)
	if err != nil {
		return err
	}
	source, err := migrations.ReadFile("migrations/" + name)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Claim the version first. Both the version and the migration commit together.
	result, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (?) ON CONFLICT(version) DO NOTHING`, version)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count > 0 {
		if _, err := tx.ExecContext(ctx, string(source)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Create(ctx context.Context, hash [32]byte, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM owners WHERE expires_at <= ?`, now.Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO owners(owner_hash, expires_at) VALUES (?, ?)`,
		hash[:], now.Add(SessionLifetime).Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func lookup(ctx context.Context, tx *sql.Tx, hash [32]byte, now time.Time, category compare.Category) (int64, Comparison, error) {
	var ownerID int64
	var comparison Comparison
	err := tx.QueryRowContext(ctx, `
		SELECT owners.id, coalesce(comparisons.id, 0), coalesce(comparisons.budget_kop, 0),
		       coalesce(comparisons.version, 1)
		FROM owners
		LEFT JOIN comparisons ON comparisons.owner_id = owners.id AND comparisons.category = ?
		WHERE owners.owner_hash = ? AND owners.expires_at > ?`, category, hash[:], now.Unix()).
		Scan(&ownerID, &comparison.ID, &comparison.Budget, &comparison.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, Comparison{}, ErrSession
	}
	return ownerID, comparison, err
}

func (s *Store) Load(ctx context.Context, hash [32]byte, now time.Time, category compare.Category) (Comparison, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Comparison{}, err
	}
	defer tx.Rollback()

	_, comparison, err := lookup(ctx, tx, hash, now, category)
	if err != nil {
		return Comparison{}, err
	}
	if comparison.ID == 0 {
		return comparison, tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, title, price_kop, condition, version,
		       coalesce(source_url, ''), extra_cost_kop, coalesce(extra_note, '')
		FROM offers
		WHERE comparison_id = ? ORDER BY id`, comparison.ID)
	if err != nil {
		return Comparison{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var offer compare.Offer
		if err := rows.Scan(&offer.ID, &offer.Title, &offer.Price, &offer.Condition, &offer.Version,
			&offer.SourceURL, &offer.ExtraCost, &offer.ExtraNote); err != nil {
			return Comparison{}, err
		}
		comparison.Offers = append(comparison.Offers, offer)
	}
	if err := rows.Err(); err != nil {
		return Comparison{}, err
	}
	return comparison, tx.Commit()
}

func (s *Store) save(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, change func(*sql.Tx, Comparison) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ownerID, comparison, err := lookup(ctx, tx, hash, now, category)
	if err != nil {
		return err
	}
	if comparison.ID == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO comparisons(owner_id, category) VALUES (?, ?) RETURNING id`,
			ownerID, category).Scan(&comparison.ID)
		if err != nil {
			return err
		}
	}
	if err := change(tx, comparison); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE owners SET expires_at = max(expires_at, ?) WHERE id = ?`,
		now.Add(SessionLifetime).Unix(), ownerID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetBudget(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, budget, version int64) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		if comparison.Budget == budget {
			return nil
		}
		if comparison.Version != version {
			return ErrStale
		}
		_, err := tx.ExecContext(ctx, `UPDATE comparisons SET budget_kop = ?, version = version + 1 WHERE id = ?`,
			budget, comparison.ID)
		return err
	})
}

func (s *Store) AddOffer(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, offer compare.Offer, key string) (int64, error) {
	var id int64
	err := s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO offers(comparison_id, title, price_kop, condition, create_key, source_url, extra_cost_kop, extra_note)
			VALUES (?, ?, ?, ?, ?, nullif(?, ''), ?, nullif(?, ''))
			ON CONFLICT(comparison_id, create_key) DO NOTHING`,
			comparison.ID, offer.Title, offer.Price, offer.Condition, key,
			offer.SourceURL, offer.ExtraCost, offer.ExtraNote)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT id FROM offers WHERE comparison_id = ? AND create_key = ?`,
			comparison.ID, key).Scan(&id)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) EditOffer(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, offer compare.Offer) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		var version int64
		var same bool
		err := tx.QueryRowContext(ctx, `
			SELECT version, title = ? AND price_kop = ? AND condition = ?
			       AND source_url IS nullif(?, '') AND extra_cost_kop IS ? AND extra_note IS nullif(?, '')
			FROM offers WHERE id = ? AND comparison_id = ?`,
			offer.Title, offer.Price, offer.Condition, offer.SourceURL, offer.ExtraCost, offer.ExtraNote,
			offer.ID, comparison.ID).Scan(&version, &same)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOffer
		}
		if err != nil || same {
			return err
		}
		if version != offer.Version {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE offers SET title = ?, price_kop = ?, condition = ?, source_url = nullif(?, ''),
			       extra_cost_kop = ?, extra_note = nullif(?, ''), version = version + 1
			WHERE id = ? AND comparison_id = ?`,
			offer.Title, offer.Price, offer.Condition, offer.SourceURL, offer.ExtraCost, offer.ExtraNote,
			offer.ID, comparison.ID)
		return err
	})
}

func (s *Store) DeleteOffer(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, id, version int64) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		var currentVersion int64
		err := tx.QueryRowContext(ctx, `
			SELECT version FROM offers WHERE id = ? AND comparison_id = ?`,
			id, comparison.ID).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOffer
		}
		if err != nil {
			return err
		}
		if version != currentVersion {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM offers WHERE id = ? AND comparison_id = ?`, id, comparison.ID)
		return err
	})
}

func (s *Store) SetPrice(ctx context.Context, hash [32]byte, now time.Time, category compare.Category, id, price, version int64) error {
	return s.save(ctx, hash, now, category, func(tx *sql.Tx, comparison Comparison) error {
		var currentPrice, currentVersion int64
		err := tx.QueryRowContext(ctx, `
			SELECT price_kop, version FROM offers WHERE id = ? AND comparison_id = ?`,
			id, comparison.ID).Scan(&currentPrice, &currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOffer
		}
		if err != nil || currentPrice == price {
			return err
		}
		if currentVersion != version {
			return ErrStale
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE offers SET price_kop = ?, version = version + 1 WHERE id = ? AND comparison_id = ?`,
			price, id, comparison.ID)
		return err
	})
}
