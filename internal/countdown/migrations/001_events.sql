-- Days the family is counting down to: a vacation, a birthday.
CREATE TABLE countdown_events (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 60),
    date       TEXT    NOT NULL CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'), -- YYYY-MM-DD
    yearly     INTEGER NOT NULL DEFAULT 0 CHECK (yearly IN (0, 1)), -- comes round every year, like a birthday
    created_at TEXT    NOT NULL -- UTC, RFC 3339
) STRICT;
