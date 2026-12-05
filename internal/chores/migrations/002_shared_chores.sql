-- A chore can now belong to several people, who either each do it ('each')
-- or take turns, one person per day it's due ('turns'). Ticks are recorded
-- per person.
--
-- SQLite can't drop chores.person_id (a foreign key), so the tables are
-- rebuilt. Old ticks are dropped before old chores, so dropping the chores
-- doesn't cascade into anything that's being kept.

CREATE TABLE chores_new (
    id         INTEGER PRIMARY KEY,
    title      TEXT    NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 60),
    repeat     TEXT    NOT NULL CHECK (repeat IN ('daily', 'weekly', 'once')),
    weekdays   INTEGER NOT NULL DEFAULT 0 CHECK (weekdays BETWEEN 0 AND 127), -- 'weekly': bit 0 = Sunday ... bit 6 = Saturday
    on_date    TEXT,                                                         -- 'once': YYYY-MM-DD
    share      TEXT    NOT NULL DEFAULT 'each' CHECK (share IN ('each', 'turns')),
    starts_on  TEXT    NOT NULL, -- YYYY-MM-DD; turns are counted from this day
    created_at TEXT    NOT NULL,
    CHECK ((repeat = 'weekly') = (weekdays > 0)),
    CHECK ((repeat = 'once') = (on_date IS NOT NULL)),
    CHECK (share = 'each' OR repeat <> 'once')
) STRICT;

-- Who a chore belongs to. For 'turns', position is the turn order.
CREATE TABLE chore_people (
    chore_id  INTEGER NOT NULL REFERENCES chores_new (id) ON DELETE CASCADE,
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    position  INTEGER NOT NULL,
    PRIMARY KEY (chore_id, person_id)
) STRICT;

CREATE INDEX chore_people_person ON chore_people (person_id);

-- One row per person per chore per day they did it.
CREATE TABLE chore_ticks (
    chore_id  INTEGER NOT NULL REFERENCES chores_new (id) ON DELETE CASCADE,
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    date      TEXT    NOT NULL, -- YYYY-MM-DD, the household's local date
    done_at   TEXT    NOT NULL, -- UTC, RFC 3339
    PRIMARY KEY (chore_id, person_id, date)
) STRICT;

INSERT INTO chores_new (id, title, repeat, weekdays, on_date, share, starts_on, created_at)
    SELECT id, title, repeat, weekdays, on_date, 'each', substr(created_at, 1, 10), created_at FROM chores;
INSERT INTO chore_people (chore_id, person_id, position)
    SELECT id, person_id, 0 FROM chores;
INSERT INTO chore_ticks (chore_id, person_id, date, done_at)
    SELECT c.chore_id, ch.person_id, c.date, c.done_at
    FROM chore_completions c JOIN chores ch ON ch.id = c.chore_id;

DROP TABLE chore_completions;
DROP TABLE chores;
ALTER TABLE chores_new RENAME TO chores; -- also renames the references in chore_people and chore_ticks

-- A chore whose last person is removed from the family goes too.
CREATE TRIGGER chores_left_with_nobody AFTER DELETE ON chore_people
WHEN NOT EXISTS (SELECT 1 FROM chore_people WHERE chore_id = OLD.chore_id)
BEGIN
    DELETE FROM chores WHERE id = OLD.chore_id;
END;
