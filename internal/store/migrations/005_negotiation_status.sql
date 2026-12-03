ALTER TABLE offers ADD COLUMN negotiation_status TEXT NOT NULL DEFAULT ''
    CHECK (negotiation_status IN ('', 'waiting', 'replied', 'agreed', 'closed'));
