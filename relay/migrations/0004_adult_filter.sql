ALTER TABLE device ADD COLUMN adult_filter_command TEXT;
ALTER TABLE device ADD COLUMN adult_filter_report TEXT;
ALTER TABLE device ADD COLUMN adult_filter_seen INTEGER NOT NULL DEFAULT 0;
CREATE TABLE retired_adult_filter_grants (epoch TEXT PRIMARY KEY);
