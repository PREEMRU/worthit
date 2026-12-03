CREATE TABLE comparisons (
    id INTEGER PRIMARY KEY,
    owner_hash BLOB NOT NULL UNIQUE CHECK(length(owner_hash) = 32),
    budget_kop INTEGER CHECK(budget_kop BETWEEN 100 AND 1000000000 AND budget_kop % 100 = 0),
    version INTEGER NOT NULL DEFAULT 1 CHECK(version > 0),
    expires_at INTEGER NOT NULL
) STRICT;

CREATE INDEX comparisons_by_expiry ON comparisons(expires_at);

CREATE TABLE offers (
    id INTEGER PRIMARY KEY,
    comparison_id INTEGER NOT NULL REFERENCES comparisons(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 160),
    price_kop INTEGER NOT NULL CHECK(price_kop BETWEEN 100 AND 1000000000 AND price_kop % 100 = 0),
    condition TEXT NOT NULL CHECK(condition IN ('new', 'used')),
    create_key TEXT NOT NULL CHECK(length(create_key) = 22),
    version INTEGER NOT NULL DEFAULT 1 CHECK(version > 0),
    UNIQUE(comparison_id, create_key)
) STRICT;
