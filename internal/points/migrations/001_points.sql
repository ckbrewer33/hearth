-- Each kid's house points, shown on the wall as an hourglass.
-- A running total rather than a log: the wall only ever shows the total.
CREATE TABLE points (
    person_id  INTEGER PRIMARY KEY REFERENCES people (id) ON DELETE CASCADE,
    points     INTEGER NOT NULL DEFAULT 0 CHECK (points >= 0),
    updated_at TEXT    NOT NULL -- UTC, RFC 3339
) STRICT;
