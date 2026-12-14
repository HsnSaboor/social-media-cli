# n8n workflows

Versioned workflow JSON, exported from the self-hosted instance at `n8n.mualim.app`.

| File | Instance workflow | Needs |
| --- | --- | --- |
| `publish-approved-drafts.json` | Content: Publish Approved Drafts (`qK8wBiswmA3mduFu`) | A Header Auth credential for `api.content.mualim.app` |

## Shape

`publish-approved-drafts.json`:

1. Manual Trigger
2. HTTP Request `GET /v1/drafts?status=approved`
3. Split Out the `data` array
4. Code node that turns `platform:accountId` strings into Zernio's `platforms` array
5. HTTP Request `POST /v1/posts`
6. HTTP Request `PATCH /v1/drafts/{id}` with `status: published` and the Zernio post id

The two HTTP Request nodes use `genericCredentialType` + `httpHeaderAuth`. Create the
credential in n8n with header `Authorization` and value `Bearer <smc-serve password>`,
then select it in both nodes before running.

## Import / export

```bash
# export everything, one file per workflow, git friendly
n8n export:workflow --all --separate --pretty --output=n8n/workflows/

# import
n8n import:workflow --separate --input=n8n/workflows/

# or through the public API (what created the workflow above)
curl -X POST -H "X-N8N-API-KEY: $N8N_API_KEY" -H 'Content-Type: application/json' \
  --data @n8n/workflows/publish-approved-drafts.json https://n8n.mualim.app/api/v1/workflows
```

Never export credentials. Drop volatile fields (`id`, `versionId`, `active`, `updatedAt`,
`shared`) before committing an API export; this file is already the clean template.
