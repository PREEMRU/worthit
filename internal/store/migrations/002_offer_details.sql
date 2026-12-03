-- Keep offer IDs stable even after deletion, since open forms refer to them.
CREATE TABLE offers_v2 (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    comparison_id INTEGER NOT NULL REFERENCES comparisons(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 160),
    price_kop INTEGER NOT NULL CHECK(price_kop BETWEEN 100 AND 1000000000 AND price_kop % 100 = 0),
    condition TEXT NOT NULL CHECK(condition IN ('new', 'used')),
    create_key TEXT NOT NULL CHECK(length(create_key) = 22),
    version INTEGER NOT NULL DEFAULT 1 CHECK(version > 0),
    source_url TEXT CHECK(length(source_url) BETWEEN 1 AND 2048),
    extra_cost_kop INTEGER CHECK(extra_cost_kop BETWEEN 0 AND 1000000000 AND extra_cost_kop % 100 = 0),
    extra_note TEXT CHECK(length(extra_note) BETWEEN 1 AND 160),
    UNIQUE(comparison_id, create_key)
) STRICT;

INSERT INTO offers_v2(id, comparison_id, title, price_kop, condition, create_key, version)
SELECT id, comparison_id, title, price_kop, condition, create_key, version FROM offers;

DROP TABLE offers;
ALTER TABLE offers_v2 RENAME TO offers;
