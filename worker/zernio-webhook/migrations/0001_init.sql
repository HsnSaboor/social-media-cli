-- Zernio webhook spool: events arrive here, the laptop pulls and acks them.
CREATE TABLE IF NOT EXISTS events (
  seq         INTEGER PRIMARY KEY AUTOINCREMENT,
  id          TEXT NOT NULL UNIQUE,  -- webhook-id, the dedupe key
  source      TEXT NOT NULL,         -- workspace key name from the URL
  event       TEXT NOT NULL,         -- X-Zernio-Event / body type
  received_at TEXT NOT NULL,
  payload     TEXT NOT NULL,
  delivered_at TEXT,
  attempts    INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS events_pending_idx ON events (seq) WHERE delivered_at IS NULL;
CREATE INDEX IF NOT EXISTS events_received_idx ON events (received_at);
