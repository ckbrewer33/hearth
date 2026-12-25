-- Pictures made on the wall's Draw page. The PNG files live in the drawings
-- folder next to the database; this table records what's there.
CREATE TABLE drawing_drawings (
    id         INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: a wall still showing a deleted drawing mustn't save over a new one
    file       TEXT    NOT NULL UNIQUE,    -- file name inside the drawings folder
    version    INTEGER NOT NULL DEFAULT 1, -- goes up with every save, so browsers know the picture changed
    updated_at TEXT    NOT NULL            -- UTC, RFC 3339 with milliseconds
) STRICT;
