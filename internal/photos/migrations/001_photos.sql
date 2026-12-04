-- Family photos for the wall. The image files live in the photos folder next
-- to the database; this table records what's there.
CREATE TABLE photos (
    id           INTEGER PRIMARY KEY,
    file         TEXT    NOT NULL UNIQUE, -- file name inside the photos folder
    content_type TEXT    NOT NULL,
    width        INTEGER NOT NULL,
    height       INTEGER NOT NULL,
    caption      TEXT    NOT NULL DEFAULT '' CHECK (length(caption) <= 120),
    created_at   TEXT    NOT NULL         -- UTC, RFC 3339
) STRICT;
