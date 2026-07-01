package handler

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/email"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/store"
)

// Config holds handler-level configuration.
type Config struct {
	PublicBaseURL  string
	SigningSecret  string
	NormalTTLHours int
	HighTTLHours   int
	APIKey         string
}

type RequestHandler struct {
	store  store.Store
	mailer *email.Sender
	cfg    Config
}

func NewRequestHandler(s store.Store, m *email.Sender, cfg Config) *RequestHandler {
	return &RequestHandler{store: s, mailer: m, cfg: cfg}
}

type createRequestBody struct {
	UserName              string `json:"userName"              binding:"required"`
	UserEmail             string `json:"userEmail"             binding:"required"`
	UserDisplayName       string `json:"userDisplayName"       binding:"required"`
	ADGroupName           string `json:"adGroupName"           binding:"required"`
	ManagerEmail          string `json:"managerEmail"          binding:"required"`
	BusinessJustification string `json:"businessJustification" binding:"required"`
	Urgency               string `json:"urgency"`
	PipelineExecutionURL  string `json:"pipelineExecutionUrl"`
}

// Create handles POST /api/request
// Creates a request record, generates tokens, and sends the approval email.
func (h *RequestHandler) Create(c *gin.Context) {
	var body createRequestBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if body.Urgency == "" {
		body.Urgency = "normal"
	}

	ttlHours := h.cfg.NormalTTLHours
	if body.Urgency == "high" {
		ttlHours = h.cfg.HighTTLHours
	}
	ttl := time.Duration(ttlHours) * time.Hour

	id := uuid.NewString()
	now := time.Now()

	approveToken := generateToken(id, "approve", h.cfg.SigningSecret, ttl)
	rejectToken := generateToken(id, "reject", h.cfg.SigningSecret, ttl)

	req := &store.Request{
		ID:                    id,
		UserName:              body.UserName,
		UserEmail:             body.UserEmail,
		UserDisplayName:       body.UserDisplayName,
		ADGroupName:           body.ADGroupName,
		ManagerEmail:          body.ManagerEmail,
		BusinessJustification: body.BusinessJustification,
		Urgency:               body.Urgency,
		PipelineExecutionURL:  body.PipelineExecutionURL,
		ApproveToken:          approveToken,
		RejectToken:           rejectToken,
		ApproveExp:            now.Add(ttl),
		RejectExp:             now.Add(ttl),
		Status:                store.StatusPending,
		CreatedAt:             now,
	}

	if err := h.store.Save(req); err != nil {
		log.Printf("ERROR save request %s: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save request"})
		return
	}

	approveURL := h.cfg.PublicBaseURL + "/approve/" + approveToken
	rejectURL := h.cfg.PublicBaseURL + "/reject/" + rejectToken

	if err := h.mailer.SendApprovalRequest(email.ApprovalRequestParams{
		ManagerEmail:          body.ManagerEmail,
		UserDisplayName:       body.UserDisplayName,
		UserName:              body.UserName,
		ADGroupName:           body.ADGroupName,
		BusinessJustification: body.BusinessJustification,
		Urgency:               body.Urgency,
		TTLHours:              ttlHours,
		ApproveURL:            approveURL,
		RejectURL:             rejectURL,
		PipelineExecutionURL:  body.PipelineExecutionURL,
		RequestID:             id,
	}); err != nil {
		log.Printf("ERROR send email for request %s: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to send approval email"})
		return
	}

	log.Printf("Request %s created — approval email sent to %s", id, body.ManagerEmail)

	c.JSON(http.StatusCreated, gin.H{
		"requestId": id,
		"status":    "pending",
	})
}

// Status handles GET /api/request/:id/status
// Called by Pipeline 1 poll loop to check if the manager has decided.
func (h *RequestHandler) Status(c *gin.Context) {
	id := c.Param("id")
	req, err := h.store.GetByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "store error"})
		return
	}
	if req == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "request not found"})
		return
	}

	resp := gin.H{
		"requestId": req.ID,
		"status":    string(req.Status),
		"decidedBy": req.DecidedBy,
	}
	if req.DecidedAt != nil {
		resp["decidedAt"] = req.DecidedAt.Format(time.RFC3339)
	}

	c.JSON(http.StatusOK, resp)
}
