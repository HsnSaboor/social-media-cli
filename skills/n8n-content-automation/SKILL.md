---
name: n8n-content-automation
description: Build n8n automations on top of the Content service and Zernio: use the Content community node or HTTP Request calls to smc-serve, wire Zernio webhooks, handle errors, and version workflows as JSON in git. Use when a task involves n8n workflows, automation of social posting, comment-to-DM flows, or the n8n instance.
---

# n8n content automation

The Content service (`smc-serve`) owns Zernio access. n8n only orchestrates: it calls
the service over HTTP and reacts to webhooks. Never put a Zernio key in an n8n
expression or a Set node; credentials belong in n8n's credential store.

## Two ways to call the service

1. **Content node** (`@saboorhsn/n8n-nodes-content`) for drafts, posts and workspace identity.
2. **HTTP Request node** for anything not covered, authenticated with a Header Auth
   credential (`Authorization: Bearer <service password>`), against the OpenAPI
   document at `GET /openapi.json`.

## Event flow

Zernio webhook -> `content.mualim.app/z/<profile>` (Cloudflare Worker spool) -> laptop
pulls and acks -> n8n workflow. Because the Worker spools events in D1, a powered-off
laptop or n8n instance loses nothing; Zernio retries for about 51 hours.

For comment-to-DM: Webhook trigger -> filter own/spam/duplicate comments -> classify ->
IF should reply -> HTTP Request `POST /v1/posts` or the messages endpoint -> log.

## Workflow hygiene

- Give every fallible node an error branch, or set an Error Workflow in the workflow settings.
- Use `Idempotency-Key` on every write, so a retried node cannot post twice.
- Do not use Execute Command to shell out to `smc`; call the service.
- Set the workflow timezone explicitly; Zernio schedules in the post's timezone.
- Export before committing: `n8n export:workflow --all --separate --pretty --output=n8n/workflows/`.
  Drop volatile ids/versionIds, never export credentials.
- Validate before activating, and re-read the workflow after saving to confirm connections.

## Pitfalls

- Test webhook URLs only fire while the editor listens; production URLs need a published workflow.
- `$json` in a branchy workflow often points at the wrong item. Prefer `$('Node').item.json.x`.
- A Merge node defaults to two inputs; a third source silently disappears.
- The n8n instance is self-hosted at `n8n.mualim.app`; `localhost:5678` on the laptop is not it.
