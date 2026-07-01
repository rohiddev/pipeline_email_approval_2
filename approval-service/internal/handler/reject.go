package handler

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/email"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/store"
)

type RejectHandler struct {
	store  store.Store
	mailer *email.Sender
	cfg    Config
}

func NewRejectHandler(s store.Store, m *email.Sender, cfg Config) *RejectHandler {
	return &RejectHandler{store: s, mailer: m, cfg: cfg}
}

// Handle processes GET /reject/:token
// Marks the request rejected and notifies the requestor.
func (h *RejectHandler) Handle(c *gin.Context) {
	token := c.Param("token")

	requestID, action, err := validateToken(token, h.cfg.SigningSecret)
	if err != nil {
		c.Data(http.StatusBadRequest, "text/html; charset=utf-8",
			errorPage("Invalid or Expired Link",
				"This rejection link is invalid or has expired.", ""))
		return
	}

	if action != "reject" {
		c.Data(http.StatusBadRequest, "text/html; charset=utf-8",
			errorPage("Wrong Link", "This is not a rejection link.", ""))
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

	if time.Now().After(req.RejectExp) {
		c.Data(http.StatusGone, "text/html; charset=utf-8",
			errorPage("Link Expired",
				fmt.Sprintf("This rejection link expired on %s.", req.RejectExp.Format("Jan 02, 2006 at 3:04 PM MST")),
				""))
		return
	}

	if err := h.store.MarkRejected(requestID, req.ManagerEmail); err != nil {
		log.Printf("ERROR mark rejected for request %s: %v", requestID, err)
		c.Data(http.StatusConflict, "text/html; charset=utf-8",
			errorPage("Already Decided",
				"This request has already been approved or rejected.", ""))
		return
	}

	log.Printf("Request %s REJECTED by %s", requestID, req.ManagerEmail)

	// Notify requestor of rejection
	if err := h.mailer.SendRejectionNotice(email.RejectionParams{
		UserEmail:       req.UserEmail,
		UserDisplayName: req.UserDisplayName,
		ADGroupName:     req.ADGroupName,
		ManagerEmail:    req.ManagerEmail,
		RequestID:       req.ID,
	}); err != nil {
		log.Printf("WARN rejection email failed for request %s: %v", requestID, err)
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8",
		successPage(req, "rejected"))
}
