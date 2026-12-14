// Zernio webhook spool for content.mualim.app.
//
// Receive -> verify -> store -> (laptop pulls) -> ack. Zernio retries for ~51h,
// so a down laptop loses nothing: events simply wait in D1.

import { authorized } from "./auth";
import { ackEvents, insertEvent, pullEvents, prune, stats } from "./store";
import { parseSecret, verify } from "./verify";

export interface Env {
  DB: D1Database;
  SERVICE_PASSWORD: string;
  WEBHOOK_SECRETS: string;
  RETENTION_DAYS?: string;
  MAX_PENDING?: string;
}

const MAX_BODY_BYTES = 2 * 1024 * 1024;

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/health") return json({ ok: true });
    if (url.pathname.startsWith("/z/") && request.method === "POST") return handleWebhook(request, env, url);
    if (url.pathname === "/pull" && request.method === "GET") return handlePull(request, env, url);
    if (url.pathname === "/ack" && request.method === "POST") return handleAck(request, env);
    if (url.pathname === "/stats" && request.method === "GET") return handleStats(request, env);
    return json({ ok: false, error: { code: "not_found", message: "no route for " + url.pathname } }, 404);
  },

  async scheduled(_controller: ScheduledController, env: Env, ctx: ExecutionContext): Promise<void> {
    ctx.waitUntil(prune(env.DB, Number(env.RETENTION_DAYS ?? 30), Number(env.MAX_PENDING ?? 5000)));
  },
};

async function handleWebhook(request: Request, env: Env, url: URL): Promise<Response> {
  const key = decodeURIComponent(url.pathname.slice("/z/".length));
  if (!key) return json({ ok: false, error: { code: "usage", message: "missing workspace key in path" } }, 400);

  const declared = Number(request.headers.get("content-length") ?? 0);
  if (declared > MAX_BODY_BYTES) return json({ ok: false, error: { code: "usage", message: "body too large" } }, 413);
  const body = await request.arrayBuffer();
  if (body.byteLength > MAX_BODY_BYTES) return json({ ok: false, error: { code: "usage", message: "body too large" } }, 413);

  const secrets = parseSecrets(env.WEBHOOK_SECRETS);
  const candidates = key === "all" ? Object.values(secrets) : secrets[key] ? [secrets[key]] : [];
  if (candidates.length === 0) {
    return json({ ok: false, error: { code: "not_found", message: "no webhook secret for " + key } }, 404);
  }

  let verified = false;
  for (const candidate of candidates) {
    const secret = parseSecret(candidate);
    if (!secret) continue;
    const result = await verify(secret, request.headers, body);
    if (result.ok) {
      verified = true;
      break;
    }
    if (result.reason === "stale_timestamp") {
      return json({ ok: false, error: { code: "auth", message: "timestamp outside tolerance" } }, 401);
    }
  }
  if (!verified) return json({ ok: false, error: { code: "auth", message: "bad signature" } }, 401);

  const text = new TextDecoder().decode(body);
  const id = request.headers.get("webhook-id") ?? crypto.randomUUID();
  const event = request.headers.get("x-zernio-event") ?? safeType(text) ?? "unknown";
  const fresh = await insertEvent(env.DB, { id, source: key, event, payload: text });
  return json({ ok: true, data: { id, stored: fresh } });
}

async function handlePull(request: Request, env: Env, url: URL): Promise<Response> {
  if (!authorized(request, env.SERVICE_PASSWORD)) return unauthorized();
  const after = Number(url.searchParams.get("after") ?? 0) || 0;
  const limit = Math.min(Math.max(Number(url.searchParams.get("limit") ?? 50) || 50, 1), 100);
  const rows = await pullEvents(env.DB, after, limit);
  const events = rows.map((row) => ({
    seq: row.seq,
    id: row.id,
    source: row.source,
    event: row.event,
    received_at: row.received_at,
    payload: safeParse(row.payload),
  }));
  const next = rows.length > 0 ? rows[rows.length - 1]!.seq : after;
  return json({ ok: true, data: { events, next } });
}

async function handleAck(request: Request, env: Env): Promise<Response> {
  if (!authorized(request, env.SERVICE_PASSWORD)) return unauthorized();
  const body = (await request.json().catch(() => null)) as { ids?: unknown } | null;
  const ids = Array.isArray(body?.ids) ? body.ids.filter((v): v is string => typeof v === "string") : [];
  const acked = await ackEvents(env.DB, ids);
  return json({ ok: true, data: { acked } });
}

async function handleStats(request: Request, env: Env): Promise<Response> {
  if (!authorized(request, env.SERVICE_PASSWORD)) return unauthorized();
  return json({ ok: true, data: await stats(env.DB) });
}

function parseSecrets(raw: string): Record<string, string> {
  if (!raw) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    const out: Record<string, string> = {};
    for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof value === "string") out[key] = value;
    }
    return out;
  } catch {
    return {};
  }
}

function safeType(text: string): string | null {
  try {
    const parsed: unknown = JSON.parse(text);
    if (parsed && typeof parsed === "object" && "type" in parsed) {
      const type = (parsed as { type: unknown }).type;
      if (typeof type === "string") return type;
    }
  } catch {
    return null;
  }
  return null;
}

function safeParse(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

function unauthorized(): Response {
  return json({ ok: false, error: { code: "auth", message: "bad or missing password" } }, 401);
}

function json(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
