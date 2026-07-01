# AD Group Approval — Full Sequence

```
Actor          IDP Workflow    Pipeline 1         Approval Svc    Manager Email   Pipeline 2   AD/LDAP
  │                │                │                   │               │              │           │
  │─ fills form ──►│                │                   │               │              │           │
  │   adGroupName  │                │                   │               │              │           │
  │   managerEmail │                │                   │               │              │           │
  │   justification│                │                   │               │              │           │
  │                │                │                   │               │              │           │
  │                │─trigger:       │                   │               │              │           │
  │                │  custom-       │                   │               │              │           │
  │                │  pipeline ────►│                   │               │              │           │
  │                │                │                   │               │              │           │
  │                │                │─POST /api/request►│               │              │           │
  │                │                │  {userName,        │               │              │           │
  │                │                │   adGroupName,     │               │              │           │
  │                │                │   managerEmail,    │               │              │           │
  │                │                │   justification}   │               │              │           │
  │                │                │                   │               │              │           │
  │                │                │                   │─ generate UUID request ID    │           │
  │                │                │                   │─ generate approve token      │           │
  │                │                │                   │─ generate reject  token      │           │
  │                │                │                   │─ store to SQLite             │           │
  │                │                │                   │               │              │           │
  │                │                │                   │─ send HTML email ───────────►│           │
  │                │                │                   │   [APPROVE] link              │           │
  │                │                │                   │   [REJECT]  link              │           │
  │                │                │                   │               │              │           │
  │                │                │◄──{requestId} ────│               │              │           │
  │                │                │                   │               │              │           │
  │                │                │── Stage 2:         │               │              │           │
  │                │                │   Poll every 5m    │               │              │           │
  │                │                │──GET /api/request/{id}/status ──►│               │           │
  │                │                │◄──{status:pending}─│               │              │           │
  │                │                │   (retry...)        │               │              │           │
  │                │                │                   │               │              │           │
  │                │                │                   │               │─ opens email │           │
  │                │                │                   │               │─ clicks      │           │
  │                │                │                   │◄─GET /approve/{token} ───────┘           │
  │                │                │                   │                                          │
  │                │                │                   │─ validate HMAC signature                 │
  │                │                │                   │─ check expiry                            │
  │                │                │                   │─ mark approved in SQLite                 │
  │                │                │                   │                                          │
  │                │                │                   │─ POST Harness webhook ──────────────────►│
  │                │                │                   │   {userName, adGroupName,                │
  │                │                │                   │    requestId, approvedBy}    (Pipeline 2 starts)
  │                │                │                   │                              │           │
  │                │                │                   │─ return HTML confirm page ──►│           │
  │                │                │                   │   "Access Approved"           │           │
  │                │                │                   │               │              │           │
  │                │                │──GET /api/request/{id}/status ──►│               │           │
  │                │                │◄──{status:approved}─│               │              │           │
  │                │                │   (poll exits)      │               │              │           │
  │                │                │                   │               │              │           │
  │                │                │                   │               │              │─ call AD ►│
  │                │                │                   │               │              │   add user │
  │                │                │                   │               │              │◄─ success ─│
  │                │                │                   │               │              │            │
  │                │                │                   │               │              │─ verify ──►│
  │                │                │                   │               │              │◄─ member ──│
  │                │                │                   │               │              │            │
  │◄── success email sent ─────────────────────────────────────────────────────────────│            │
  │    "You have been added to {adGroupName}"                                           │            │
```

## Token Lifecycle

```
POST /api/request
  → generates: approve_token = HMAC(requestId:approve:expiry, secret)
  → generates: reject_token  = HMAC(requestId:reject:expiry,  secret)
  → stores both in SQLite with TTL
  → embeds both in email

GET /approve/{approve_token}
  1. Split token on "." → payload + signature
  2. Re-sign payload with same secret → compare
  3. Decode payload → extract requestId, action, expiry
  4. Check expiry (reject if past)
  5. Check action == "approve"
  6. UPDATE requests SET status='approved' WHERE id=? AND status='pending'
     (atomic — first writer wins, idempotent for retries)
  7. Fire Harness Pipeline 2 webhook
  8. Return HTML confirmation

GET /reject/{reject_token}
  Same validation flow — marks rejected, sends rejection email to requestor.
```

## Failure Modes

| Failure | What happens |
|---|---|
| Email delivery failure | Pipeline 1 Stage 1 aborts — admin notified via Stage 4 |
| Manager ignores email | Tokens expire after TTL (48h normal / 24h high). Pipeline 1 Stage 2 aborts on retry exhaustion |
| Approval-service down during click | Manager sees error page. Token is not consumed (not marked used) — safe to click again when service recovers |
| Pipeline 2 trigger failure after approval | Store shows "approved". Pipeline 1 Stage 2 exits correctly. Platform team can manually re-trigger Pipeline 2 with the requestId |
| AD API failure in Pipeline 2 | Pipeline 2 aborts. Admin notified via Stage 4 |
| Double-click Approve | First click wins (SQL: `WHERE status='pending'`). Second click returns "Already Decided" page |

## Vault Secrets Required

| Secret | Vault Path | Env Var |
|---|---|---|
| Approval service API key | `secret/data/platform-engineering/approval-service/api_key` | `APPROVAL_SERVICE_API_KEY` |
| Token signing secret | `secret/data/platform-engineering/approval-service/signing_secret` | `TOKEN_SIGNING_SECRET` |
| SMTP password | `secret/data/platform-engineering/smtp/password` | `SMTP_PASSWORD` |
| Harness PAT | `secret/data/platform-engineering/harness/api_key` | `HARNESS_API_KEY` |
| AD mgmt API token | `secret/data/platform-engineering/ad-management/api_token` | injected by Harness secret store |
