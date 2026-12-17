---
name: zernio-via-smc
description: "Route every Zernio task through the `smc` CLI instead of the Zernio MCP server or the raw Zernio API. Use when a task mentions Zernio, social posting, scheduling, channels, profiles, DMs, comments, analytics or webhooks."
---

# Zernio through smc

Never call the Zernio API or MCP server directly in this environment. `smc` already
merges every workspace key into one command tree and prints one JSON envelope.

```bash
smc skill --format json     # the whole contract, generated from the command tree
smc posts create --help
```

## Task map

| Task | Command |
| --- | --- |
| Which workspace does this key act in | `smc workspace verify [name]` |
| List workspace profiles and keys | `smc workspace list` |
| Add another Zernio key | `smc workspace add <name> --api-key-stdin` |
| Channels / connected accounts | `smc accounts list [--all] [--profile-id]` |
| One account | `smc accounts get <accountId>` |
| Zernio profiles | `smc profiles list` / `smc profiles get <profileId>` |
| Posts | `smc posts list [--status] [--all]` / `get` / `create` / `delete` / `retry` |
| Schedule or publish | `smc posts create --account platform:accountId --text ... --schedule <RFC3339>` |
| Upload media | `smc media upload <file>` |
| Conversations | `smc messages conversations` / `smc messages thread <id>` |
| Send a DM | `smc messages send --account <id> --to <id> --text ...` |
| Comments | `smc comments list` / `smc comments reply <id> --text ...` / `private-reply` |
| Webhook endpoints | `smc webhooks list|create|delete|test|deliveries` |
| Spooled events | `smc events pull [--ack]` / `smc events ack <id...>` / `smc events stats` |
| Local drafts | `smc drafts create|list|show|edit|add-media|delete|publish` |
| Anything else | `smc api <METHOD> <path> [--query k=v] [--data @file]` |

## The official Zernio skills are reference only

`zernio-schedule-post`, `zernio-connect-account`, `zernio-list-analytics`,
`zernio-send-message`, `zernio-run-ads`, `zernio-manage-blog-articles` and
`zernio-audit-conversion-tracking` document request fields and platform quirks. Read them
for field names, then translate the call into an `smc` command. If a field has no CLI
flag, send it with `smc api` using the exact documented body.

## Rules

- Zernio owns scheduling: pass `--schedule`, never build a cron.
- A key sees one workspace; rate limits are shared per workspace, so don't fan out
  blindly across profiles.
- `scheduledFor` without an offset is wall-clock in `timezone`. Always pass an offset or
  a timezone.
- Media uploads expire in 7 days; attach them to a post soon after uploading.
- `partial` and `failed` are normal post outcomes: retry the failed destinations with
  `smc posts retry`.
- Never print API keys. `smc` masks them, keep it that way.
