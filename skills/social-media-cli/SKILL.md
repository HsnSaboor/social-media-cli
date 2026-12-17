---
name: social-media-cli
description: "Use the `smc` CLI to read and write social media content across every Zernio workspace: list channels, create and schedule posts, upload media, send DMs, reply to comments, manage webhook endpoints, and keep local drafts. Use when a task mentions Zernio, social posting, scheduling, drafts, or the smc and smc-serve commands."
---

# social-media-cli

`smc` merges every Zernio workspace key into one command tree and keeps local drafts.
`smc-serve` exposes the same capabilities over HTTP for n8n and agents.

For anything Zernio-facing, also load `zernio-via-smc`; for anything video-facing,
`remotion-video-projects` and `faster-remotion`.

## Discovery first

Never guess a flag. The CLI documents itself:

```bash
smc skill --format json        # whole tree, exit codes, envelope
smc posts create --help
```

## Workspaces

One Zernio API key acts in one workspace (profiles and connected accounts inside it),
and rate limits are per workspace. Add one profile per workspace:

```bash
smc workspace add personal --api-key-stdin
smc workspace list
smc workspace verify personal      # GET /auth/verify
smc --profile saas accounts list
```

Key resolution: `--api-key`, then the profile's `api_key_env`, then `ZERNIO_API_KEY`,
then `~/.config/smc/credentials.toml` (0600 only).

## Output contract

One JSON envelope per invocation on stdout, or a table on a terminal:

```json
{"ok": true, "data": {}, "meta": {"version": "0.1.0", "profile": "personal", "duration_ms": 12}, "error": null}
```

Branch on the exit code, not on text: `0` ok, `2` usage, `3` auth, `4` not found,
`5` rate limited, `6` network, `7` server, `8` conflict. On failure `data` is null and
`error` carries `{code, message, hint, details}`.

## Core workflows

```bash
smc accounts list --all
smc posts list --status scheduled
smc posts create --file post.json                 # authoritative Zernio body
smc posts create --account instagram:acc_1 --text "hi" --schedule 2026-12-20T10:00:00+05:00
smc posts get <id> && smc posts retry <id>
smc media upload ./clip.mp4                      # returns the hosted URL
smc api GET /accounts --query limit=5            # any endpoint, raw body back
```

Drafts are files on disk (`drafts/<id>/post.md`, `drafts/<id>/media/`) indexed in
SQLite; edit the files, the index follows:

```bash
smc drafts create --title launch --body-file draft.md --platform x:acc_1
smc drafts list --status draft
smc drafts edit <id> --body-file draft.md
smc drafts add-media <id> ./cover.png
smc drafts publish <id> --schedule 2026-12-20T10:00:00Z
```

## Pitfalls

- `scheduledFor` without an offset is wall-clock in `timezone` (default UTC). Always pass an offset or a timezone.
- A past schedule publishes immediately and returns a job, not a finished post.
- Media uploads expire (7 days); attach them to a post soon after uploading.
- `partial` and `failed` are normal post outcomes. Retry failed destinations with `smc posts retry`.
- v2 rejects unknown fields. Send a documented body, or let `--file` be the exact JSON.
- X destinations can be refused with `402` when the account has no balance.

See `references/commands.md` for the full command map.
