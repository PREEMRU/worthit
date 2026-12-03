CREATE TEMP TABLE migration_003_sequence (seq INTEGER NOT NULL);
INSERT INTO migration_003_sequence
SELECT coalesce((SELECT seq FROM sqlite_sequence WHERE name = 'offers'), 0);

ALTER TABLE offers RENAME TO offers_old;
ALTER TABLE comparisons RENAME TO comparisons_old;

CREATE TABLE owners (
    id INTEGER PRIMARY KEY,
    owner_hash BLOB NOT NULL UNIQUE CHECK(length(owner_hash) = 32),
    expires_at INTEGER NOT NULL
) STRICT;

CREATE INDEX owners_by_expiry ON owners(expires_at);

CREATE TABLE comparisons (
    id INTEGER PRIMARY KEY,
    owner_id INTEGER NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK(category IN ('laptop', 'phone')),
    budget_kop INTEGER CHECK(budget_kop BETWEEN 100 AND 1000000000 AND budget_kop % 100 = 0),
    version INTEGER NOT NULL DEFAULT 1 CHECK(version > 0),
    UNIQUE(owner_id, category)
) STRICT;

CREATE TABLE offers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    comparison_id INTEGER NOT NULL REFERENCES comparisons(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 160),
    condition TEXT NOT NULL CHECK(condition IN ('new', 'used')),
    price_kop INTEGER NOT NULL CHECK(price_kop BETWEEN 100 AND 1000000000 AND price_kop % 100 = 0),
    create_key TEXT NOT NULL CHECK(length(create_key) = 22),
    version INTEGER NOT NULL DEFAULT 1 CHECK(version > 0),
    source_url TEXT CHECK(length(source_url) BETWEEN 1 AND 2048),
    extra_cost_kop INTEGER CHECK(extra_cost_kop BETWEEN 0 AND 1000000000 AND extra_cost_kop % 100 = 0),
    extra_note TEXT CHECK(length(extra_note) BETWEEN 1 AND 160),
    UNIQUE(comparison_id, create_key)
) STRICT;

CREATE TABLE laptop_specs (
    offer_id INTEGER PRIMARY KEY REFERENCES offers(id) ON DELETE CASCADE,
    cpu TEXT CHECK(length(cpu) BETWEEN 1 AND 100),
    gpu TEXT CHECK(length(gpu) BETWEEN 1 AND 100),
    ram_gb INTEGER CHECK(ram_gb BETWEEN 1 AND 2048),
    storage_gb INTEGER CHECK(storage_gb BETWEEN 1 AND 131072),
    screen_hundredths INTEGER CHECK(screen_hundredths BETWEEN 500 AND 3000),
    refresh_hz INTEGER CHECK(refresh_hz BETWEEN 1 AND 1000),
    weight_g INTEGER CHECK(weight_g BETWEEN 100 AND 15000)
) STRICT;

CREATE TABLE phone_specs (
    offer_id INTEGER PRIMARY KEY REFERENCES offers(id) ON DELETE CASCADE,
    storage_gb INTEGER CHECK(storage_gb BETWEEN 1 AND 16384),
    ram_gb INTEGER CHECK(ram_gb BETWEEN 1 AND 128),
    battery_health_pct INTEGER CHECK(battery_health_pct BETWEEN 1 AND 100),
    screen_hundredths INTEGER CHECK(screen_hundredths BETWEEN 200 AND 1500),
    os TEXT CHECK(os IN ('android', 'ios', 'other')),
    battery_mah INTEGER CHECK(battery_mah BETWEEN 100 AND 50000),
    refresh_hz INTEGER CHECK(refresh_hz BETWEEN 1 AND 1000),
    esim INTEGER CHECK(esim IN (0, 1))
) STRICT;

INSERT INTO owners(id, owner_hash, expires_at)
SELECT id, owner_hash, expires_at FROM comparisons_old;

INSERT INTO comparisons(id, owner_id, category, budget_kop, version)
SELECT id, id, 'laptop', budget_kop, version FROM comparisons_old;

INSERT INTO offers(id, comparison_id, title, condition, price_kop, create_key, version,
                   source_url, extra_cost_kop, extra_note)
SELECT id, comparison_id, title, condition, price_kop, create_key, version,
       source_url, extra_cost_kop, extra_note FROM offers_old;

-- A failed check aborts the same transaction that records the migration.
CREATE TEMP TABLE migration_003_check (ok INTEGER NOT NULL CHECK(ok = 1));
INSERT INTO migration_003_check VALUES
    ((SELECT count(*) FROM comparisons_old) = (SELECT count(*) FROM owners)),
    ((SELECT count(*) FROM comparisons_old) = (SELECT count(*) FROM comparisons)),
    ((SELECT count(*) FROM offers_old) = (SELECT count(*) FROM offers));

INSERT INTO migration_003_check
SELECT NOT EXISTS (
    SELECT id, owner_hash, expires_at FROM comparisons_old
    EXCEPT SELECT id, owner_hash, expires_at FROM owners
);
INSERT INTO migration_003_check
SELECT NOT EXISTS (
    SELECT id, id, 'laptop', budget_kop, version FROM comparisons_old
    EXCEPT SELECT id, owner_id, category, budget_kop, version FROM comparisons
);
INSERT INTO migration_003_check
SELECT NOT EXISTS (
    SELECT id, comparison_id, title, condition, price_kop, create_key, version,
           source_url, extra_cost_kop, extra_note FROM offers_old
    EXCEPT SELECT id, comparison_id, title, condition, price_kop, create_key, version,
                  source_url, extra_cost_kop, extra_note FROM offers
);

DROP TABLE offers_old;
DROP TABLE comparisons_old;

-- SQLite creates no sequence row for a table copied without offers.
UPDATE sqlite_sequence
SET seq = max(seq, (SELECT seq FROM migration_003_sequence))
WHERE name = 'offers';
INSERT INTO sqlite_sequence(name, seq)
SELECT 'offers', seq FROM migration_003_sequence
WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'offers');

INSERT INTO migration_003_check SELECT NOT EXISTS (SELECT 1 FROM pragma_foreign_key_check);
DROP TABLE migration_003_check;
DROP TABLE migration_003_sequence;
