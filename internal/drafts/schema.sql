PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS drafts (
	id             TEXT PRIMARY KEY,
	title          TEXT NOT NULL DEFAULT '',
	body           TEXT NOT NULL DEFAULT '',
	media          TEXT NOT NULL DEFAULT '[]',
	platforms      TEXT NOT NULL DEFAULT '[]',
	status         TEXT NOT NULL DEFAULT 'draft',
	zernio_post_id TEXT NOT NULL DEFAULT '',
	scheduled_for  TEXT NOT NULL DEFAULT '',
	created_at     TEXT NOT NULL,
	updated_at     TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS drafts_status_idx ON drafts (status);
CREATE INDEX IF NOT EXISTS drafts_updated_idx ON drafts (updated_at DESC);
