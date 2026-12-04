-- Chores belong to a person and repeat every day, on chosen weekdays, or happen once.
CREATE TABLE chores (
    id         INTEGER PRIMARY KEY,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    title      TEXT    NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 60),
    repeat     TEXT    NOT NULL CHECK (repeat IN ('daily', 'weekly', 'once')),
    weekdays   INTEGER NOT NULL DEFAULT 0 CHECK (weekdays BETWEEN 0 AND 127), -- 'weekly': bit 0 = Sunday ... bit 6 = Saturday
    on_date    TEXT,                                                         -- 'once': YYYY-MM-DD
    created_at TEXT    NOT NULL,
    CHECK ((repeat = 'weekly') = (weekdays > 0)),
    CHECK ((repeat = 'once') = (on_date IS NOT NULL))
) STRICT;

CREATE INDEX chores_person ON chores (person_id);

-- One row per chore per day it was done. The date is the household's local date.
CREATE TABLE chore_completions (
    chore_id INTEGER NOT NULL REFERENCES chores (id) ON DELETE CASCADE,
    date     TEXT    NOT NULL, -- YYYY-MM-DD
    done_at  TEXT    NOT NULL, -- UTC, RFC 3339
    PRIMARY KEY (chore_id, date)
) STRICT;
