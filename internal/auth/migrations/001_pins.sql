-- Parents' PINs, as bcrypt hashes. While nobody has one, Settings are open
-- to anyone; once a parent has one, changes need a parent's PIN.
CREATE TABLE auth_pins (
    person_id INTEGER PRIMARY KEY REFERENCES people (id) ON DELETE CASCADE,
    hash      TEXT    NOT NULL,
    set_at    TEXT    NOT NULL -- UTC, RFC 3339
) STRICT;

-- Only parents have PINs: making a parent a kid removes theirs.
CREATE TRIGGER auth_pins_parents_only AFTER UPDATE OF role ON people
WHEN NEW.role <> 'parent'
BEGIN
    DELETE FROM auth_pins WHERE person_id = NEW.id;
END;
