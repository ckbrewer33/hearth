-- A copy of the Google Calendar events Hearth shows: yesterday to two weeks
-- ahead, for the calendars chosen in Settings. Google is the source of truth;
-- every sync replaces a calendar's rows. Keeping them here means the wall
-- shows the calendar straight after a restart, and through internet outages.
CREATE TABLE calendar_events (
    calendar_id TEXT    NOT NULL,
    event_id    TEXT    NOT NULL,
    title       TEXT    NOT NULL,
    location    TEXT    NOT NULL DEFAULT '',
    all_day     INTEGER NOT NULL CHECK (all_day IN (0, 1)),
    -- All-day events: YYYY-MM-DD, with end the day after the last day (as Google has it).
    -- Others: UTC, RFC 3339.
    start       TEXT    NOT NULL,
    end         TEXT    NOT NULL,
    PRIMARY KEY (calendar_id, event_id)
) STRICT;
