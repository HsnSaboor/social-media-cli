# Zernio webhook spool

Receives Zernio v2 webhooks at `content.mualim.app`, verifies the Standard Webhooks
signature, stores each event in D1, and serves a pull/ack API for the laptop.

Nothing is lost when the laptop is off: Zernio retries for about 51 hours and events
wait in D1 until pulled.

## Routes

| Route | Auth | Purpose |
| --- | --- | --- |
| `POST /z/<profile>` | webhook signature | one workspace's deliveries |
| `POST /z/all` | webhook signature (any configured secret) | combined endpoint |
| `GET /pull?after=<seq>&limit=50` | bearer password | pending events, `{events, next}` |
| `POST /ack` `{ids: []}` | bearer password | mark events delivered |
| `GET /stats` | bearer password | pending/delivered counts |
| `GET /health` | none | liveness |

## Setup

```bash
bun install
bunx wrangler d1 create content-webhooks
# paste the returned database_id into wrangler.jsonc
bunx wrangler d1 migrations apply content-webhooks --remote
bunx wrangler secret put SERVICE_PASSWORD   # same password smc-serve uses
bunx wrangler secret put WEBHOOK_SECRETS    # {"personal":"whsec_...","saas":"whsec_..."}
bunx wrangler deploy
```

`content.mualim.app` needs no manual DNS record: `custom_domain: true` creates it.

Secrets are `whsec_` plus base64 bytes, the value Zernio returns when you create a
webhook endpoint. Register one Zernio endpoint per workspace, URL
`https://content.mualim.app/z/<profile>`, and copy its secret into `WEBHOOK_SECRETS`.

## Retention

The daily cron deletes delivered events older than `RETENTION_DAYS` and caps the pending
backlog at `MAX_PENDING`.
