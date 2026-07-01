# AD Group Access Request — Email Approval Pipeline

> Author: Rohid Dev · github.com/rohiddev

Self-service AD group access with **manager approval via email** — no Harness login required from
the approver. One click in the email fires the provisioning pipeline.

---

## How It Works (30-second summary)

```
User submits IDP form
  → Pipeline 1 calls approval-service → email sent to manager
     → Manager clicks [APPROVE] in email
        → approval-service fires Pipeline 2 via Harness webhook
           → Pipeline 2 adds user to AD group → user notified
```

See `ARCHITECTURE.md` for the full design and `docs/flow-sequence.md` for the detailed sequence.

---

## Components

| File / Folder | Purpose |
|---|---|
| `harness/workflow/adgroup_request_workflow.yaml` | IDP self-service form (user fills this) |
| `harness/pipelines/pipeline_1_send_email.yaml` | Send email + poll for manager decision |
| `harness/pipelines/pipeline_2_execute_add.yaml` | Add user to AD group after approval |
| `harness/triggers/trigger_adgroup_execute.yaml` | Custom webhook trigger for Pipeline 2 |
| `approval-service/` | Go microservice — generates tokens, serves email links, fires webhook |
| `docs/flow-sequence.md` | Full sequence diagram + failure mode table |

---

## Prerequisites

- Harness account with a project (`cfgIDPproject`) under org `cfg_sandbox_dev`
- Harness delegate `act-delegate-k8s-ephub-p2r1` running in your cluster
- HashiCorp Vault reachable from the delegate for secret injection
- SMTP relay accessible from the approval-service pod
- Internal reverse proxy or ingress for the approval-service (so manager email links work)
- Your AD management API endpoint (or Azure AD app registration / LDAP access)

---

## Setup Steps

### 1. Store secrets in Vault

```bash
vault kv put secret/platform-engineering/approval-service/api_key \
  value="<generate-a-random-32-char-string>"

vault kv put secret/platform-engineering/approval-service/signing_secret \
  value="<generate-a-random-64-char-string>"

vault kv put secret/platform-engineering/smtp/password \
  value="<your-smtp-password>"

vault kv put secret/platform-engineering/harness/api_key \
  value="pat.<your-harness-pat>"
```

### 2. Configure approval-service

Edit `approval-service/config.yaml`:

```yaml
server:
  publicBaseUrl: "https://approval.internal.example.com"   # manager-reachable URL

smtp:
  host: "smtp.example.com"
  port: 587
  user: "noreply-idp@example.com"
  from: "Platform Engineering <noreply-idp@example.com>"

harness:
  pipeline2WebhookUrl: "https://app.harness.io/gateway/pipeline/api/webhook/custom/<TOKEN>/v3?accountIdentifier=<ACCOUNT>&orgIdentifier=cfg_sandbox_dev&projectIdentifier=cfgIDPproject&pipelineIdentifier=adgroup_add_execute&triggerIdentifier=adgroup_execute_webhook_trigger"
```

Get the webhook URL from: **Harness → Triggers → adgroup_execute_webhook_trigger → Copy Webhook URL**

### 3. Deploy approval-service to Kubernetes

```bash
# Build and push image
docker build -t your-registry/approval-service:latest approval-service/
docker push your-registry/approval-service:latest

# Apply k8s manifests (create your own Deployment + Service + PVC for /data)
# Key env vars to inject from Vault:
#   APPROVAL_SERVICE_API_KEY
#   TOKEN_SIGNING_SECRET
#   SMTP_PASSWORD
#   HARNESS_API_KEY
```

Minimum Kubernetes resources:
- `Deployment` — 1 replica, `approval-service` container
- `Service` — ClusterIP on port 8080 (for pipeline HTTP steps), NodePort/Ingress for manager links
- `PersistentVolumeClaim` — mounted at `/data` for SQLite persistence

### 4. Register Harness secrets

In Harness (`Settings → Secrets`), create these text secrets that Pipeline 1 will read:

| Harness Secret Name | Value |
|---|---|
| `approval_service_api_key` | Value of Vault `approval-service/api_key` |
| `ad_management_api_base_url` | Your AD API base URL |
| `ad_management_api_token` | AD API bearer token |
| `smtp_host` | SMTP host (for Pipeline 2 success email) |
| `smtp_port` | SMTP port |
| `smtp_user` | SMTP username |
| `smtp_password` | SMTP password |

### 5. Import Harness pipelines

In Harness → Pipelines → Import from Git (or paste YAML directly):
1. `harness/pipelines/pipeline_1_send_email.yaml` → identifier: `adgroup_request_send_email`
2. `harness/pipelines/pipeline_2_execute_add.yaml` → identifier: `adgroup_add_execute`

### 6. Create the custom webhook trigger for Pipeline 2

In Harness → Pipeline `adgroup_add_execute` → Triggers → Add → Custom Webhook

- Name: `adgroup execute webhook trigger`
- Identifier: `adgroup_execute_webhook_trigger`

Copy the generated webhook URL into `approval-service/config.yaml` → `harness.pipeline2WebhookUrl`.

Alternatively, import `harness/triggers/trigger_adgroup_execute.yaml` and get the URL from the Triggers page after import.

### 7. Register the IDP Workflow

In Harness IDP → Self-Service Flows → Register → paste `harness/workflow/adgroup_request_workflow.yaml`.

Update the `url:` field in the workflow YAML to match your Harness account ID and pipeline URL.

---

## Approval Email Preview

```
Subject: [Action Required] AD Group Access Request — dso-sysid-08284-developer

┌──────────────────────────────────────────────────────────────────┐
│  AD Group Access Request                                          │
│  Action required from you as the requestor's manager             │
├──────────────────────────────────────────────────────────────────┤
│  Requestor           John Smith (D108991)                         │
│  Requested AD Group  dso-sysid-08284-developer                   │
│  Business Justification                                           │
│  │ Need access for Project X CI/CD deployment pipeline.          │
│  Link Expiry         48 hours (single-use)                       │
├──────────────────────────────────────────────────────────────────┤
│         [APPROVE ACCESS]          [REJECT REQUEST]               │
└──────────────────────────────────────────────────────────────────┘
```

---

## Key Design Decisions

### Why not Harness Native Approvals?

Harness native approvals require the approver to have a Harness user account and log in.
Managers across the enterprise are not all Harness users.

### Why a microservice instead of a long-running pipeline?

Harness pipelines cannot directly serve HTTP to an external actor (the manager's browser).
The approval-service bridges this gap: it hosts the approve/reject endpoints and fires the
Harness webhook trigger on the approved path.

### Why HMAC tokens instead of a database lookup with a random UUID?

HMAC tokens are self-verifying — the service can validate the token without a database round-trip
(useful for stateless scaling). The database lookup is still done to enforce single-use and check
current status, but the signature check happens first, filtering forged tokens instantly.

### Why SQLite instead of PostgreSQL?

Single-replica, low-volume use case (access requests are infrequent). SQLite with WAL mode handles
the concurrent read/write pattern safely. Swap to PostgreSQL if you need multi-replica deployment.

---

## Extending This Pattern

| Variation | How |
|---|---|
| Add a second approver (4-eyes) | After Stage 2 in Pipeline 1 exits with `approved`, add a Harness Approval Stage gated on `org.security_team` before triggering Pipeline 2 |
| Slack instead of email | Replace `mailer.SendApprovalRequest` with a Slack message containing deep-link buttons (requires Slack app with interactive components) |
| Multi-group request | Matrix loop in Pipeline 2 over `adGroupName.split(',')` |
| Audit to ServiceNow | Add a ShellScript step in Pipeline 2 that creates a ServiceNow change record with the requestId |
| Token expiry reminder | Add a cron job to the approval-service that re-sends the email 24h before expiry if status is still `pending` |
