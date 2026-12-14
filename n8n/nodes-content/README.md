# @saboorhsn/n8n-nodes-content

n8n community node for the Content service (`smc-serve`).

## Credentials

| Field | Value |
| --- | --- |
| Base URL | `https://api.content.mualim.app` (or wherever `smc-serve` is reachable) |
| Password | the shared password `smc-serve` was started with |

The credential test calls `POST /v1/auth/check`.

## Resources and operations

| Resource | Operations |
| --- | --- |
| Draft | Create, Get, Get Many, Update, Delete |
| Post | Create, Get, Get Many, Retry, Delete |
| Workspace | Get Identity |

`Post: Create` takes the Zernio payload verbatim as JSON (`platforms`, `scheduledFor`,
`timezone`, `mediaItems`, `title`) plus an optional `Idempotency-Key`. `Post: Get Many`
follows `pagination.nextCursor` when Return All is on and returns one item per post.

## Build

```bash
bun install
bun run build      # n8n-node build
bun run lint
bun run dev        # link into a local n8n
```

## Install into n8n

Publish to npm, then in n8n: Settings -> Community nodes -> Install
`@saboorhsn/n8n-nodes-content`. For development, `bun run dev` links the package into
the local n8n instance.
