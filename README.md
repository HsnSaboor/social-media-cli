# social-media-cli

One Go CLI and one small HTTP service that merge every Zernio workspace key into a
single interface, keep local drafts, and feed n8n.

| Piece | What it is |
| --- | --- |
| `cmd/smc` | The CLI: Zernio in one command tree, local drafts, `smc skill` for agents |
| `cmd/smc-serve` | HTTP service with password auth, used by n8n and agents |
| `worker/zernio-webhook` | Cloudflare Worker at `content.mualim.app` that spools webhooks into D1 |
| `n8n/nodes-content` | `@saboorhsn/n8n-nodes-content` community node |
| `skills/` | Agent skills: `social-media-cli`, `zernio-via-smc`, `social-media-index`, `remotion-video-projects`, `faster-remotion`, `remotion-index` |

## Requirements

Go 1.27+ for the CLI and service. Bun or Node 20+ for the Worker and the n8n node.

## Build

```bash
make build          # bin/smc, bin/smc-serve
make check          # go vet + go test
```

## Configure

```bash
smc config init
smc workspace add personal --api-key-stdin   # paste the Zernio key
smc workspace add saas --api-key-stdin
smc workspace list
smc workspace verify saas                   # GET /auth/verify
```

Keys resolve in this order: `--api-key`, the profile's `api_key_env`, `ZERNIO_API_KEY`,
then `credentials.toml` (mode 0600 only). `config.toml` lives in `~/.config/smc/`,
drafts default to `./drafts`, the index to `~/.local/share/smc/drafts.db`.

One Zernio key sees one workspace (profiles and connected accounts inside it), and rate
limits are per workspace. Several workspaces therefore need several profiles.

## Everyday commands

```bash
smc accounts list --all
smc posts list --status scheduled
smc posts create --account instagram:acc_123 --text "hello" --schedule 2026-12-20T10:00:00+05:00
smc posts get <postId>
smc posts retry <postId>
smc media upload ./clip.mp4
smc messages send --account acc_1 --to @someone --text "hi"
smc comments reply <commentId> --text "thanks"
smc webhooks list
smc api GET /accounts --query limit=5        # any endpoint, no limitations
```

Drafts are files plus an index, meant to be edited by you or an agent:

```bash
smc drafts create --title "launch" --body-file draft.md --platform x:acc_1
smc drafts list --status draft
smc drafts edit <id> --body-file draft.md
smc drafts add-media <id> ./cover.png
smc drafts publish <id> --schedule 2026-12-20T10:00:00Z
```

## Output contract

Every command prints one JSON envelope on stdout (or a table on a terminal):

```json
{"ok": true, "data": {}, "meta": {"version": "0.1.0", "profile": "personal", "duration_ms": 12}, "error": null}
```

Exit codes: `0` ok, `1` generic, `2` usage, `3` auth, `4` not found, `5` rate limited,
`6` network, `7` server, `8` local conflict. `smc skill --format json` prints the whole
contract, generated from the command tree.

## Service

```bash
SMC_PASSWORD='...' bin/smc-serve          # or: smc serve
curl -X POST localhost:8787/v1/auth/check -H 'Authorization: Bearer ...'
```

`GET /health` and `GET /openapi.json` are public; everything under `/v1` needs the
password as a bearer token. The OpenAPI document is the contract the n8n node and
agents use.

## Webhook Worker

```bash
cd worker/zernio-webhook
bun install
bunx wrangler d1 create content-webhooks       # put the id in wrangler.jsonc
bunx wrangler d1 migrations apply content-webhooks --remote
bunx wrangler secret put SERVICE_PASSWORD      # same password as smc-serve
bunx wrangler secret put WEBHOOK_SECRETS       # JSON: {"personal":"whsec_...","saas":"whsec_..."}
bunx wrangler deploy
```

Then create a Zernio webhook endpoint per workspace pointing at
`https://content.mualim.app/z/<profile>` with the matching `whsec_` secret (Zernio v2
uses Standard Webhooks signatures). The laptop pulls with:

```bash
curl -H 'Authorization: Bearer ...' 'https://content.mualim.app/pull?after=0'
curl -X POST -H 'Authorization: Bearer ...' -d '{"ids":["msg_1"]}' https://content.mualim.app/ack
```

## n8n node

```bash
cd n8n/nodes-content
bun install
bun run build
```

Credential: Base URL (`https://api.content.mualim.app`) plus the service password.

## Skills

```bash
cp -r skills/* ~/.agents/skills/
```

Each skill is a directory with `SKILL.md` (plus references where useful).

## Layout

```
cmd/{smc,smc-serve}       binaries
internal/
  cli                     cobra command tree
  config                  XDG paths, TOML profiles, 0600 credentials
  drafts                  SQLite index + files on disk
  zernio                  API v2 client: raw bodies, retry, pagination
  auth webhooks server    service pieces
  output skilldoc         envelope, tables, agent contract
worker/zernio-webhook     Cloudflare Worker spool
n8n/nodes-content         community node package
skills/                   agent skills
```
