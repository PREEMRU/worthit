ALTER TABLE comparisons ADD COLUMN minimum_metric TEXT
    CHECK(minimum_metric IN ('ram', 'storage', 'screen', 'refresh', 'weight', 'battery_health', 'battery_capacity'));

ALTER TABLE comparisons ADD COLUMN minimum_value INTEGER
    CHECK((minimum_metric IS NULL AND minimum_value IS NULL)
       OR (minimum_metric IS NOT NULL AND minimum_value IS NOT NULL AND minimum_value > 0));
