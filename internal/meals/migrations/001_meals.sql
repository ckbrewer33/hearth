-- The menu plan: what's for dinner, one entry per day. A day without a meal has no row.
CREATE TABLE meals (
    date        TEXT    PRIMARY KEY CHECK (length(date) = 10), -- YYYY-MM-DD
    text        TEXT    NOT NULL CHECK (length(text) BETWEEN 1 AND 200), -- first line: the meal; the rest: side dishes
    crossed_off INTEGER NOT NULL DEFAULT 0 CHECK (crossed_off IN (0, 1))
) STRICT;
