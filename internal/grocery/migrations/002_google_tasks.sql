-- Two-way sync with a Google Tasks list (see sync.go).
ALTER TABLE grocery_items ADD COLUMN google_id TEXT; -- the matching Google task, once there is one

-- Local changes not yet sent to Google, counted so the sync can tell whether
-- the item changed again while it was talking to Google.
ALTER TABLE grocery_items ADD COLUMN changes INTEGER NOT NULL DEFAULT 0 CHECK (changes >= 0);

-- Removed here, but Google hasn't been told yet. Every query for the list skips these.
ALTER TABLE grocery_items ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1));

CREATE UNIQUE INDEX grocery_items_google_id ON grocery_items (google_id) WHERE google_id IS NOT NULL;
