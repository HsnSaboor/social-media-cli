---
name: social-media-index
description: "Router for all social media and Zernio skills on this machine: the smc CLI, the Zernio-through-smc rule, and the official Zernio reference skills. Use when a task posts, schedules, messages, replies to comments, reads analytics or manages webhook endpoints."
---

# Social media index

One rule governs this whole group: **Zernio is used through `smc`**, never through its MCP server or raw API. The official Zernio skills are field reference, not a way to call the API.

## Load order

1. `social-media-cli` for the command tree, output contract and draft workflow.
2. `zernio-via-smc` for the task-to-command map and the rules.
3. One official `zernio-*` skill only when you need exact request fields or platform quirks.
4. The n8n pack (`using-n8n-mcp-skills`) when the job is an automation rather than a one-off.

## Skills

| Skill | Owns |
| --- | --- |
| `social-media-cli` | The `smc` and `smc-serve` commands: workspaces, accounts, posts, media, messages, comments, webhooks, events, drafts, raw `api`, `skill` |
| `zernio-via-smc` | Routing rule: every Zernio task becomes an `smc` command; official skills are reference |
| `zernio-schedule-post` | Post request fields, platform options, scheduling semantics |
| `zernio-connect-account` | OAuth connection flow for a platform account |
| `zernio-list-analytics` | Per-post and per-account metrics fields and freshness |
| `zernio-send-message` | DM payloads: WhatsApp templates, media, IG/FB/Telegram |
| `zernio-run-ads` | Paid ad campaign fields |
| `zernio-manage-blog-articles` | WordPress/Shopify blog article fields |
| `zernio-audit-conversion-tracking` | Scoring a site's ad conversion signal leakage |

## Recipes

**Post something now or later**

```bash
smc media upload ./clip.mp4                       # returns the hosted URL
smc posts create --account instagram:acc_1 --text "..." --schedule 2026-12-20T10:00:00+05:00
smc posts get <id>                                # watch status
smc posts retry <id>                              # only failed destinations
```

**Comment to DM**

```bash
smc comments list --account <id> --post <postId>
smc comments private-reply <commentId> --text "..."
```

**Analytics**: `smc api GET /metrics/posts --query fromDate=...` (fields in `zernio-list-analytics`).

**Automation**: build the workflow in n8n, call `smc-serve` over HTTP, keep the logic in a versioned workflow JSON.

## Rules

- Scheduling is Zernio's job: pass a time, never build a cron.
- One API key sees one workspace; rate limits are shared inside it.
- `scheduledFor` without an offset is wall-clock in `timezone`.
- Media uploads expire in 7 days; attach them soon after uploading.
- `partial` and `failed` are normal outcomes, not errors: retry failed destinations.
- v2 refuses unknown fields: send documented bodies or use `--file` with exact JSON.
- Never print API keys or the service password.
