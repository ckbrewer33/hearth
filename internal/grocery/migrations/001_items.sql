-- The shared household shopping list.
CREATE TABLE grocery_items (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 100),
    done       INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
    created_at TEXT    NOT NULL,  -- UTC, RFC 3339
    done_at    TEXT               -- UTC, RFC 3339; NULL until checked off
) STRICT;
