// D1 access for the webhook spool.

export interface EventRow {
  seq: number;
  id: string;
  source: string;
  event: string;
  received_at: string;
  payload: string;
}

export interface InsertInput {
  id: string;
  source: string;
  event: string;
  payload: string;
}

// insertEvent returns false when the delivery was already stored.
export async function insertEvent(db: D1Database, input: InsertInput): Promise<boolean> {
  const result = await db
    .prepare("INSERT OR IGNORE INTO events (id, source, event, received_at, payload) VALUES (?, ?, ?, ?, ?)")
    .bind(input.id, input.source, input.event, new Date().toISOString(), input.payload)
    .run();
  return (result.meta?.changes ?? 0) > 0;
}

export async function pullEvents(db: D1Database, after: number, limit: number): Promise<EventRow[]> {
  const { results } = await db
    .prepare(
      "SELECT seq, id, source, event, received_at, payload FROM events WHERE delivered_at IS NULL AND seq > ? ORDER BY seq LIMIT ?",
    )
    .bind(after, limit)
    .all<EventRow>();
  return results;
}

export async function ackEvents(db: D1Database, ids: string[]): Promise<number> {
  if (ids.length === 0) return 0;
  const now = new Date().toISOString();
  const stmt = db.prepare("UPDATE events SET delivered_at = ?, attempts = attempts + 1 WHERE id = ? AND delivered_at IS NULL");
  const results = await db.batch(ids.map((id) => stmt.bind(now, id)));
  return results.reduce((sum, r) => sum + (r.meta?.changes ?? 0), 0);
}

export interface Stats {
  pending: number;
  delivered: number;
  oldestPending: string | null;
}

export async function stats(db: D1Database): Promise<Stats> {
  const counts = await db
    .prepare("SELECT SUM(CASE WHEN delivered_at IS NULL THEN 1 ELSE 0 END) AS pending, SUM(CASE WHEN delivered_at IS NOT NULL THEN 1 ELSE 0 END) AS delivered, MIN(CASE WHEN delivered_at IS NULL THEN received_at END) AS oldest FROM events")
    .first<{ pending: number | null; delivered: number | null; oldest: string | null }>();
  return {
    pending: counts?.pending ?? 0,
    delivered: counts?.delivered ?? 0,
    oldestPending: counts?.oldest ?? null,
  };
}

// prune drops old delivered rows and caps the pending backlog.
export async function prune(db: D1Database, retentionDays: number, maxPending: number): Promise<void> {
  const cutoff = new Date(Date.now() - retentionDays * 86_400_000).toISOString();
  await db.prepare("DELETE FROM events WHERE delivered_at IS NOT NULL AND delivered_at < ?").bind(cutoff).run();
  await db
    .prepare(
      "DELETE FROM events WHERE seq <= (SELECT MAX(seq) - ? FROM events) AND delivered_at IS NULL",
    )
    .bind(maxPending)
    .run();
}
