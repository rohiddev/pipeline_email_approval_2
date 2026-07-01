# AD Group Access Request — Email Approval Pattern

> Author: Rohid Dev · github.com/rohiddev

---

## Problem

A user requests access to an AD group. Before the group membership is changed:
1. The user's manager must **approve** the request
2. The approval must happen **inside the email itself** (one-click, no login required)
3. The approval must **trigger a Harness pipeline** that executes the AD group change

Harness native approvals require the approver to be a Harness user. Managers are not always
Harness users. This pattern solves that gap.

---

## Solution: Token-Gated Approval Webhook

The key insight: **the approval link IS the trigger**.

We deploy a lightweight Go microservice (`approval-service`) that:
- Generates a short-lived signed token per request
- Embeds an `Approve` and `Reject` link in the manager's email
- When the manager clicks Approve — it fires the Harness pipeline via custom webhook trigger
- Tokens are single-use and expire after 48 hours

---

## Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────────┐
│  HARNESS IDP                                                         │
│                                                                      │
│  ┌──────────────────────────────────┐                               │
│  │  IDP Workflow                    │                               │
│  │  (user fills form)               │                               │
│  │  · userName                      │                               │
│  │  · adGroupName                   │                               │
│  │  · businessJustification         │                               │
│  └────────────────┬─────────────────┘                               │
│                   │ trigger:harness-custom-pipeline                  │
│                   ▼                                                  │
│  ┌──────────────────────────────────┐                               │
│  │  PIPELINE 1: ad_group_request    │                               │
│  │                                  │                               │
│  │  Stage 1: Send Approval Email    │                               │
│  │  · Http step → approval-service  │                               │
│  │    POST /api/request             │                               │
│  │    body: {userName, adGroup,     │                               │
│  │           managerEmail,          │                               │
│  │           justification}         │                               │
│  │                                  │                               │
│  │  Stage 2: Poll for Decision      │                               │
│  │  · Http step polls               │                               │
│  │    GET /api/request/{id}/status  │                               │
│  │    every 5m, up to 48h           │                               │
│  │  · Assertion: status != pending  │                               │
│  │                                  │                               │
│  │  Stage 3: Notify Requestor       │                               │
│  └──────────────────────────────────┘                               │
└─────────────────────────────────────────────────────────────────────┘
              │
              │ POST /api/request
              ▼
┌─────────────────────────────────────────────────────────────────────┐
│  APPROVAL SERVICE  (Go / Gin)                                        │
│  Deployed in-cluster — reachable via Harness delegate               │
│                                                                      │
│  POST /api/request                                                   │
│  · Generates UUID request ID                                         │
│  · Generates approve token (HMAC-signed, 48h TTL)                   │
│  · Generates reject  token (HMAC-signed, 48h TTL)                   │
│  · Stores request + tokens in SQLite (or Redis)                      │
│  · Sends email to manager:                                           │
│    ┌────────────────────────────────────────────────────────────┐   │
│    │  Subject: [Action Required] AD Group Access Request        │   │
│    │                                                             │   │
│    │  John Smith has requested access to:                        │   │
│    │  Group: dso-sysid-08284-developer                          │   │
│    │  Reason: Need access for Project X deployment              │   │
│    │                                                             │   │
│    │  [APPROVE ACCESS]          [REJECT REQUEST]               │   │
│    │  https://approval.internal/approve/{approve_token}         │   │
│    │  https://approval.internal/reject/{reject_token}           │   │
│    │                                                             │   │
│    │  Links expire in 48 hours. Single use.                     │   │
│    └────────────────────────────────────────────────────────────┘   │
│  · Returns: {requestId, status: "pending"}                          │
│                                                                      │
│  GET /api/request/{id}/status                                        │
│  · Returns: {requestId, status: "pending|approved|rejected",         │
│              decidedBy, decidedAt}                                   │
│                                                                      │
│  GET /approve/{token}    ← manager clicks this in email             │
│  · Validates token (HMAC, TTL, not-used)                            │
│  · Marks request approved in store                                   │
│  · Fires PIPELINE 2 via Harness custom webhook trigger              │
│    POST harness-webhook?payload={userName,adGroup,requestId}         │
│  · Returns: HTML confirmation page (no login needed)                 │
│                                                                      │
│  GET /reject/{token}     ← manager clicks this in email             │
│  · Validates token                                                   │
│  · Marks request rejected in store                                   │
│  · Sends rejection email to requestor                               │
│  · Returns: HTML confirmation page                                   │
└─────────────────────────────────────────────────────────────────────┘
              │ Harness custom webhook trigger (approved path only)
              ▼
┌─────────────────────────────────────────────────────────────────────┐
│  PIPELINE 2: ad_group_add_execute                                    │
│                                                                      │
│  Stage 1: Add User to AD Group                                       │
│  · ShellScript step                                                  │
│    · Reads: <+trigger.payload.userName>                              │
│    · Reads: <+trigger.payload.adGroupName>                           │
│    · Calls AD/LDAP or Azure AD Graph API                            │
│    · Or calls internal AD management API                            │
│                                                                      │
│  Stage 2: Verify Membership                                          │
│  · Http step — query AD to confirm membership                        │
│                                                                      │
│  Stage 3: Notify Requestor on Success                                │
│  · Email: "You have been added to {adGroupName}"                    │
│                                                                      │
│  Stage 4: Notify Admin on Failure                                    │
│  · when: pipelineStatus: Failure                                     │
│  · Email admin DL with all inputs + retry link                      │
└─────────────────────────────────────────────────────────────────────┘
```

---

## Why NOT use Harness Native Approvals?

| Constraint | Harness Native Approval | This Pattern |
|---|---|---|
| Approver must be Harness user | YES — blocking | NO — any email address |
| Approval requires login | YES | NO — one-click in email |
| Email content customizable | Limited | Fully custom HTML |
| Works for external managers | NO | YES |
| Audit trail | Harness UI only | Service store + Harness execution log |
| Token expiry | None (manual close) | 48h configurable TTL |
| Single-use enforcement | No | Yes — token burned on use |

---

## Component Inventory

```
pipeline_email_approval_2/
├── ARCHITECTURE.md                          ← this file
├── README.md                                ← setup guide
│
├── harness/
│   ├── workflow/
│   │   └── adgroup_request_workflow.yaml    ← IDP self-service form
│   ├── pipelines/
│   │   ├── pipeline_1_send_email.yaml       ← send email + poll for decision
│   │   └── pipeline_2_execute_add.yaml      ← add user to AD group
│   └── triggers/
│       └── trigger_adgroup_execute.yaml     ← custom webhook trigger for pipeline 2
│
├── approval-service/                        ← Go microservice
│   ├── cmd/
│   │   └── main.go
│   ├── internal/
│   │   ├── handler/
│   │   │   ├── request.go                   ← POST /api/request
│   │   │   ├── approve.go                   ← GET /approve/{token}
│   │   │   ├── reject.go                    ← GET /reject/{token}
│   │   │   └── status.go                    ← GET /api/request/{id}/status
│   │   ├── store/
│   │   │   └── store.go                     ← SQLite request store
│   │   ├── email/
│   │   │   └── sender.go                    ← SMTP email with HTML template
│   │   └── harness/
│   │       └── trigger.go                   ← fire harness webhook
│   ├── go.mod
│   ├── Dockerfile
│   └── config.yaml
│
└── docs/
    └── flow-sequence.md                     ← sequence diagram (text)
```

---

## Token Design

```
approve_token = base64url( requestId + ":" + "approve" + ":" + unix_expiry )
             + "." + HMAC-SHA256( payload, SIGNING_SECRET )

reject_token  = base64url( requestId + ":" + "reject"  + ":" + unix_expiry )
             + "." + HMAC-SHA256( payload, SIGNING_SECRET )
```

- Single-use: token row marked `used=true` on first redemption
- Expiry: 48h from issue time (configurable via `config.yaml`)
- Signing secret: pulled from HashiCorp Vault at startup

---

## Security Notes

- The approval-service must be **not public-facing** — it is reachable only by the Harness delegate (in-cluster) for the Pipeline 1 HTTP calls, and by managers via an internal reverse proxy for the email links
- Tokens are HMAC-signed — forging a token without the signing secret is not possible
- Both tokens (approve + reject) are generated for the same request. Redeeming one invalidates the other automatically (they share `requestId` — the first to be marked `decided` wins)
- Vault path for signing secret: `secret/data/platform-engineering/approval-service/signing_secret`
- Vault path for SMTP credentials: `secret/data/platform-engineering/smtp/password`
- Vault path for Harness PAT: `secret/data/platform-engineering/harness/api_key`

---

## Sequence — Happy Path (Approval)

```
User         IDP Workflow   Pipeline 1    Approval Service    Manager Email    Pipeline 2    AD
 │                │               │               │                │                │         │
 │─ fills form ──►│               │               │                │                │         │
 │                │─ trigger ────►│               │                │                │         │
 │                │               │─POST /request►│                │                │         │
 │                │               │               │─ generate ─────│                │         │
 │                │               │               │   tokens       │                │         │
 │                │               │               │─ send email ──►│                │         │
 │                │               │◄── {id} ──────│                │                │         │
 │                │               │               │                │                │         │
 │                │               │─ poll status ─►(every 5m)      │                │         │
 │                │               │               │                │                │         │
 │                │               │               │                │─ click ────────│         │
 │                │               │               │◄── GET /approve/{token}         │         │
 │                │               │               │─ validate ─────│                │         │
 │                │               │               │─ fire webhook ─────────────────►│         │
 │                │               │               │─ show HTML ────►                │         │
 │                │               │               │                │                │         │
 │                │               │◄── approved ──│                │                │         │
 │                │               │  (next poll)  │                │                │         │
 │                │               │               │                │                │─add ───►│
 │                │               │               │                │                │         │
 │◄── notify ────│               │               │                │                │         │
```

---

## Backlinks

- `harness/pipelines/pipeline_1_send_email.yaml`
- `harness/pipelines/pipeline_2_execute_add.yaml`
- `harness/workflow/adgroup_request_workflow.yaml`
- `approval-service/`
