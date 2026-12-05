CREATE TABLE comparisons_with_pc (
    id INTEGER PRIMARY KEY,
    owner_id INTEGER NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK(category IN ('laptop', 'phone', 'pc')),
    budget_kop INTEGER CHECK(budget_kop BETWEEN 100 AND 1000000000 AND budget_kop % 100 = 0),
    version INTEGER NOT NULL DEFAULT 1 CHECK(version > 0),
    minimum_metric TEXT CHECK(minimum_metric IN ('ram', 'storage', 'screen', 'refresh', 'weight', 'battery_health', 'battery_capacity')),
    minimum_value INTEGER CHECK((minimum_metric IS NULL AND minimum_value IS NULL)
        OR (minimum_metric IS NOT NULL AND minimum_value IS NOT NULL AND minimum_value > 0)),
    UNIQUE(owner_id, category)
) STRICT;

INSERT INTO comparisons_with_pc(id, owner_id, category, budget_kop, version, minimum_metric, minimum_value)
SELECT id, owner_id, category, budget_kop, version, minimum_metric, minimum_value FROM comparisons;

DROP TABLE comparisons;
ALTER TABLE comparisons_with_pc RENAME TO comparisons;

CREATE TABLE pc_specs (
    offer_id INTEGER PRIMARY KEY REFERENCES offers(id) ON DELETE CASCADE,
    own_build INTEGER NOT NULL CHECK(own_build IN (0, 1)),
    cpu TEXT NOT NULL CHECK(length(cpu) <= 100),
    gpu TEXT NOT NULL CHECK(length(gpu) <= 100),
    ram_gb INTEGER CHECK(ram_gb BETWEEN 1 AND 2048),
    storage_gb INTEGER CHECK(storage_gb BETWEEN 1 AND 131072),
    ram_model TEXT NOT NULL CHECK(length(ram_model) <= 100),
    storage_model TEXT NOT NULL CHECK(length(storage_model) <= 100),
    motherboard TEXT NOT NULL CHECK(length(motherboard) <= 100),
    psu TEXT NOT NULL CHECK(length(psu) <= 100),
    pc_case TEXT NOT NULL CHECK(length(pc_case) <= 100),
    cooler TEXT NOT NULL CHECK(length(cooler) <= 100),
    part_prices TEXT NOT NULL CHECK(json_valid(part_prices) AND json_array_length(part_prices) = 8)
) STRICT;

CREATE TEMP TABLE migration_007_integrity (ok INTEGER NOT NULL CHECK(ok = 1));
INSERT INTO migration_007_integrity SELECT NOT EXISTS (SELECT 1 FROM pragma_foreign_key_check);
DROP TABLE migration_007_integrity;
