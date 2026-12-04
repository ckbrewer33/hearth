CREATE TABLE settings (
    key        TEXT PRIMARY KEY, -- "<feature>.<name>", e.g. "weather.location"
    value      TEXT NOT NULL,    -- JSON
    updated_at TEXT NOT NULL     -- UTC, RFC 3339
) STRICT;
