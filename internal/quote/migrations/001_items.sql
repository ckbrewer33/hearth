-- Quotes the family adds (a scripture, a saying); the wall shows one a day.
CREATE TABLE quote_items (
    id         INTEGER PRIMARY KEY,
    text       TEXT    NOT NULL CHECK (length(trim(text)) BETWEEN 1 AND 200),
    source     TEXT    NOT NULL DEFAULT '' CHECK (length(source) <= 80), -- who said it or where it's from; '' if not given
    shown_on   TEXT,          -- YYYY-MM-DD, the last day it was today's quote; NULL if it never was
    created_at TEXT    NOT NULL -- UTC, RFC 3339
) STRICT;
