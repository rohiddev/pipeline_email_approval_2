package handler

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/harness"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/store"
)

type ApproveHandler struct {
	store      store.Store
	harnessCli *harness.Client
	cfg        Config
}

func NewApproveHandler(s store.Store, h *harness.Client, cfg Config) *ApproveHandler {
	return &ApproveHandler{store: s, harnessCli: h, cfg: cfg}
}

// Handle processes GET /approve/:token
// This is the link the manager clicks in the approval email.
// No authentication required — the signed token IS the proof of authorization.
func (h *ApproveHandler) Handle(c *gin.Context) {
	token := c.Param("token")

	requestID, action, err := validateToken(token, h.cfg.SigningSecret)
	if err != nil {
		c.Data(http.StatusBadRequest, "text/html; charset=utf-8",
			errorPage("Invalid or Expired Link",
				"This approval link is invalid or has expired. Please contact the requestor to re-submit the request.",
				""))
		return
	}

	if action != "approve" {
		c.Data(http.StatusBadRequest, "text/html; charset=utf-8",
			errorPage("Wrong Link", "This is not an approval link.", ""))
		return
	}

	req, err := h.store.GetByID(requestID)
	if err != nil || req == nil {
		c.Data(http.StatusNotFound, "text/html; charset=utf-8",
			errorPage("Request Not Found", "The access request could not be found.", ""))
		return
	}

	if req.Status != store.StatusPending {
		c.Data(http.StatusOK, "text/html; charset=utf-8",
			alreadyDecidedPage(req))
		return
	}

	if time.Now().After(req.ApproveExp) {
		c.Data(http.StatusGone, "text/html; charset=utf-8",
			errorPage("Link Expired",
				fmt.Sprintf("This approval link expired on %s.", req.ApproveExp.Format("Jan 02, 2006 at 3:04 PM MST")),
				req.PipelineExecutionURL))
		return
	}

	// Mark approved in store (atomic — first writer wins)
	if err := h.store.MarkApproved(requestID, req.ManagerEmail); err != nil {
		log.Printf("ERROR mark approved for request %s: %v", requestID, err)
		c.Data(http.StatusConflict, "text/html; charset=utf-8",
			errorPage("Already Decided",
				"This request has already been approved or rejected.",
				req.PipelineExecutionURL))
		return
	}

	log.Printf("Request %s APPROVED by %s — firing Pipeline 2", requestID, req.ManagerEmail)

	// Fire Pipeline 2 via Harness custom webhook trigger
	if err := h.harnessCli.TriggerPipeline2(harness.Pipeline2Payload{
		UserName:        req.UserName,
		UserEmail:       req.UserEmail,
		UserDisplayName: req.UserDisplayName,
		ADGroupName:     req.ADGroupName,
		RequestID:       req.ID,
		ApprovedBy:      req.ManagerEmail,
		ApprovedAt:      time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		log.Printf("ERROR trigger pipeline 2 for request %s: %v", requestID, err)
		// Do not roll back the approval — Pipeline 2 can be re-triggered manually.
		// The store already shows "approved" so Pipeline 1 poll will also exit cleanly.
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8",
		successPage(req, "approved"))
}

// ── HTML page helpers ─────────────────────────────────────────────────────────

func successPage(req *store.Request, decision string) []byte {
	verb := "approved"
	msg := fmt.Sprintf(
		`<strong>%s</strong> has been granted access to <strong>%s</strong>.<br><br>
		The provisioning pipeline has been triggered automatically.`,
		req.UserDisplayName, req.ADGroupName,
	)
	if decision == "rejected" {
		verb = "rejected"
		msg = fmt.Sprintf(
			`<strong>%s</strong>'s request to join <strong>%s</strong> has been rejected.<br><br>
			The requestor has been notified.`,
			req.UserDisplayName, req.ADGroupName,
		)
	}
	_ = verb

	return []byte(fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="UTF-8"><title>Request %s</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
         background: #f4f9f6; display:flex; align-items:center; justify-content:center;
         min-height:100vh; margin:0; }
  .card { background:#fff; border-radius:12px; padding:40px 48px; max-width:500px;
          box-shadow: 0 4px 24px rgba(0,0,0,0.08); text-align:center; }
  .icon { font-size:48px; margin-bottom:16px; }
  h1 { color:#155030; margin-bottom:12px; font-size:24px; }
  p { color:#4a7a5a; line-height:1.6; }
  .badge { display:inline-block; background:#5ba872; color:#fff; padding:6px 16px;
           border-radius:20px; font-size:13px; font-weight:600; margin-top:20px; }
  .meta { color:#999; font-size:12px; margin-top:16px; }
</style>
</head>
<body>
<div class="card">
  <div class="icon">✅</div>
  <h1>Request %s</h1>
  <p>%s</p>
  <div class="badge">Action complete</div>
  <p class="meta">Request ID: %s</p>
</div>
</body>
</html>`, decision, decision, msg, req.ID))
}

func alreadyDecidedPage(req *store.Request) []byte {
	return []byte(fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="UTF-8"><title>Already Decided</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
         background: #f4f9f6; display:flex; align-items:center; justify-content:center;
         min-height:100vh; margin:0; }
  .card { background:#fff; border-radius:12px; padding:40px 48px; max-width:500px;
          box-shadow: 0 4px 24px rgba(0,0,0,0.08); text-align:center; }
  h1 { color:#155030; font-size:22px; }
  p  { color:#4a7a5a; }
</style>
</head>
<body>
<div class="card">
  <div style="font-size:48px">ℹ️</div>
  <h1>Already Decided</h1>
  <p>This request has already been <strong>%s</strong>.<br>No further action is needed.</p>
  <p style="color:#999;font-size:12px">Request ID: %s</p>
</div>
</body>
</html>`, string(req.Status), req.ID))
}

func errorPage(title, message, pipelineURL string) []byte {
	link := ""
	if pipelineURL != "" {
		link = fmt.Sprintf(`<p><a href="%s" style="color:#5ba872">View Pipeline Execution</a></p>`, pipelineURL)
	}
	return []byte(fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="UTF-8"><title>%s</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
         background: #f4f9f6; display:flex; align-items:center; justify-content:center;
         min-height:100vh; margin:0; }
  .card { background:#fff; border-radius:12px; padding:40px 48px; max-width:500px;
          box-shadow: 0 4px 24px rgba(0,0,0,0.08); text-align:center; }
  h1 { color:#c0392b; font-size:22px; }
  p  { color:#555; }
</style>
</head>
<body>
<div class="card">
  <div style="font-size:48px">⚠️</div>
  <h1>%s</h1>
  <p>%s</p>
  %s
</div>
</body>
</html>`, title, title, message, link))
}
