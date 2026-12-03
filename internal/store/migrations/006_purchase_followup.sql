ALTER TABLE offers ADD COLUMN finalist INTEGER NOT NULL DEFAULT 0 CHECK (finalist IN (0, 1));
ALTER TABLE offers ADD COLUMN inspection_note TEXT NOT NULL DEFAULT '' CHECK (length(inspection_note) <= 1000);

CREATE UNIQUE INDEX offers_one_finalist ON offers(comparison_id) WHERE finalist = 1;

CREATE TABLE offer_prices (
    id INTEGER PRIMARY KEY,
    offer_id INTEGER NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    price_kop INTEGER NOT NULL CHECK (price_kop BETWEEN 100 AND 1000000000 AND price_kop % 100 = 0),
    recorded_at INTEGER
) STRICT;
CREATE INDEX offer_prices_by_offer ON offer_prices(offer_id, id DESC);

-- The time of an existing price is unknown.
INSERT INTO offer_prices(offer_id, price_kop) SELECT id, price_kop FROM offers;

CREATE TABLE pair_shares (
    token_hash BLOB PRIMARY KEY CHECK (length(token_hash) = 32),
    offer_a INTEGER NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    offer_b INTEGER NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    reverse_order INTEGER NOT NULL CHECK (reverse_order IN (0, 1)),
    expires_at INTEGER NOT NULL,
    CHECK (offer_a < offer_b),
    UNIQUE (offer_a, offer_b)
) STRICT;

CREATE TABLE owner_transfers (
    owner_id INTEGER PRIMARY KEY REFERENCES owners(id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    expires_at INTEGER NOT NULL,
    claimed_hash BLOB CHECK (length(claimed_hash) = 32)
) STRICT;
