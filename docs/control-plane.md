# Control Plane & Team Mode (`vmx-server` + `vmx up`)

For multi-developer teams or zero-polling webhook dispatch, run the lightweight `vmx-server` control plane and connect each developer's Linux machine with `vmx up`.

## Architecture

- **Control Plane (`vmx-server`):** stateless HTTP + WebSocket hub. Receives GitHub `workflow_job` webhooks, verifies HMAC-SHA256 signatures, enforces actor matching, syncs `vars.VMX_ONLINE`, generates one-time JIT runner tokens, and dispatches `run_job` over WebSocket.
- **Zero access to secrets or code:** source code, secrets, logs, and artifacts travel **directly** between the developer's microVM and GitHub. The control plane only handles metadata and short-lived JIT tokens.

## 1. Start `vmx-server`

```bash
vmx-server \
  --addr :8080 \
  --public-url https://vmx.example.com \
  --webhook-secret "$VMX_WEBHOOK_SECRET" \
  --auth-token "$VMX_AUTH_TOKEN" \
  --github-token "$GITHUB_TOKEN" \
  --repos owner/repo-a,owner/repo-b
```

Endpoints exposed:

| Endpoint | Purpose |
| --- | --- |
| `GET /healthz` | Health check (`{"ok":true}`) |
| `GET /status` | Lists connected daemons and managed repositories |
| `GET /ws` | Authenticated WebSocket endpoint for `vmx up` daemons |
| `POST /webhooks/github` | HMAC-verified GitHub `workflow_job` webhook receiver |
| `GET /setup/manifest` | 1-click GitHub App Manifest creation page |
| `GET /setup/callback` | Exchanges manifest code for App credentials |

## 2. Create your GitHub App (1 click)

Open `https://vmx.example.com/setup/manifest` in a browser and click **Create GitHub App**. GitHub pre-fills the required permissions:

- Repository: `Actions (Read)`, `Administration (Read & Write)`, `Variables (Read & Write)`
- Organization: `Self-hosted runners (Read & Write)`
- Webhook event: `workflow_job`

## 3. Connect developer machines

Each developer installs `vmx` and starts their local daemon:

```bash
vmx up \
  --server https://vmx.example.com \
  --token "$VMX_AUTH_TOKEN" \
  --max-jobs 2
```

When a developer connects, `vmx-server` adds their GitHub login to `vars.VMX_ONLINE`. When they disconnect, it removes their login so their jobs automatically fall back to `ubuntu-latest`.
