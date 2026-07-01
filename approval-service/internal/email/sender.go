package email

import (
	"fmt"
	"net/smtp"
	"strings"
)

// Config holds SMTP connection settings.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
}

// Sender sends transactional emails via SMTP.
type Sender struct {
	cfg Config
}

func NewSender(cfg Config) *Sender {
	return &Sender{cfg: cfg}
}

// ApprovalRequestParams is the data needed to send the manager approval email.
type ApprovalRequestParams struct {
	ManagerEmail          string
	UserDisplayName       string
	UserName              string
	ADGroupName           string
	BusinessJustification string
	Urgency               string
	TTLHours              int
	ApproveURL            string
	RejectURL             string
	PipelineExecutionURL  string
	RequestID             string
}

// RejectionParams is the data needed to notify the requestor of a rejection.
type RejectionParams struct {
	UserEmail       string
	UserDisplayName string
	ADGroupName     string
	ManagerEmail    string
	RequestID       string
}

// SendApprovalRequest sends the manager a one-click approve/reject email.
func (s *Sender) SendApprovalRequest(p ApprovalRequestParams) error {
	urgencyBadge := ""
	if p.Urgency == "high" {
		urgencyBadge = `<span style="background:#e74c3c;color:#fff;padding:3px 10px;border-radius:12px;font-size:12px;font-weight:600;margin-left:8px;">HIGH URGENCY</span>`
	}

	subject := fmt.Sprintf("[Action Required] AD Group Access Request — %s", p.ADGroupName)

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif;
         background:#f4f9f6; margin:0; padding:0; }
  .wrapper { max-width:560px; margin:32px auto; background:#fff;
             border-radius:12px; box-shadow:0 4px 24px rgba(0,0,0,0.08); overflow:hidden; }
  .header  { background:#155030; padding:28px 36px; }
  .header h1 { color:#fff; margin:0; font-size:20px; font-weight:600; }
  .header p  { color:#a8d5b5; margin:4px 0 0; font-size:13px; }
  .body { padding:28px 36px; }
  .field { margin-bottom:16px; }
  .field label { display:block; font-size:11px; font-weight:700; color:#2d7d4f;
                 text-transform:uppercase; letter-spacing:0.06em; margin-bottom:4px; }
  .field p { margin:0; color:#1b1b1b; font-size:14px; line-height:1.5; }
  .justification { background:#f4f9f6; border-left:3px solid #5ba872;
                   padding:10px 14px; border-radius:4px; font-style:italic;
                   color:#2c3e50; font-size:13px; margin-top:8px; }
  .actions { text-align:center; padding:24px 36px 32px; background:#f9fafb;
             border-top:1px solid #eef2ee; }
  .btn { display:inline-block; padding:14px 32px; border-radius:8px; font-size:15px;
         font-weight:700; text-decoration:none; margin:0 8px; }
  .btn-approve { background:#5ba872; color:#fff; }
  .btn-reject  { background:#fff; color:#c0392b; border:2px solid #c0392b; }
  .footer { padding:16px 36px; text-align:center; color:#aaa; font-size:11px; }
</style>
</head>
<body>
<div class="wrapper">
  <div class="header">
    <h1>AD Group Access Request %s</h1>
    <p>Action required from you as the requestor's manager</p>
  </div>
  <div class="body">
    <div class="field">
      <label>Requestor</label>
      <p>%s (%s)</p>
    </div>
    <div class="field">
      <label>Requested AD Group</label>
      <p><strong>%s</strong></p>
    </div>
    <div class="field">
      <label>Business Justification</label>
      <div class="justification">%s</div>
    </div>
    <div class="field">
      <label>Link Expiry</label>
      <p>These links are valid for <strong>%d hours</strong> and are single-use.</p>
    </div>
    <div class="field">
      <label>Request ID</label>
      <p style="color:#999;font-size:12px">%s</p>
    </div>
  </div>
  <div class="actions">
    <p style="color:#555;margin-bottom:20px;font-size:14px">
      Click one of the buttons below to approve or reject this request.<br>
      <strong>No login required.</strong>
    </p>
    <a href="%s" class="btn btn-approve">APPROVE ACCESS</a>
    <a href="%s" class="btn btn-reject">REJECT REQUEST</a>
  </div>
  <div class="footer">
    Platform Engineering &nbsp;·&nbsp; Harness IDP
  </div>
</div>
</body>
</html>`,
		urgencyBadge,
		p.UserDisplayName, p.UserName,
		p.ADGroupName,
		p.BusinessJustification,
		p.TTLHours,
		p.RequestID,
		p.ApproveURL,
		p.RejectURL,
	)

	return s.send(p.ManagerEmail, subject, body)
}

// SendRejectionNotice notifies the requestor that their request was rejected.
func (s *Sender) SendRejectionNotice(p RejectionParams) error {
	subject := fmt.Sprintf("Access Request Rejected — %s", p.ADGroupName)

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="UTF-8">
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
         background:#f4f9f6; margin:0; padding:0; }
  .wrapper { max-width:520px; margin:32px auto; background:#fff; border-radius:12px;
             box-shadow:0 4px 24px rgba(0,0,0,0.08); overflow:hidden; }
  .header { background:#c0392b; padding:24px 32px; }
  .header h1 { color:#fff; margin:0; font-size:18px; }
  .body { padding:24px 32px; color:#2c3e50; font-size:14px; line-height:1.6; }
  .footer { padding:12px 32px; text-align:center; color:#aaa; font-size:11px; }
</style>
</head>
<body>
<div class="wrapper">
  <div class="header"><h1>Access Request Rejected</h1></div>
  <div class="body">
    <p>Hi %s,</p>
    <p>Your manager has reviewed and <strong>rejected</strong> your request to join the AD group
    <strong>%s</strong>.</p>
    <p>If you believe this is an error or have additional context to provide, please discuss
    with your manager and re-submit the request with an updated justification.</p>
    <p style="color:#999;font-size:12px">Request ID: %s</p>
  </div>
  <div class="footer">Platform Engineering &nbsp;·&nbsp; Harness IDP</div>
</div>
</body>
</html>`,
		p.UserDisplayName,
		p.ADGroupName,
		p.RequestID,
	)

	return s.send(p.UserEmail, subject, body)
}

func (s *Sender) send(to, subject, htmlBody string) error {
	auth := smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)

	msg := buildMIME(s.cfg.From, to, subject, htmlBody)

	return smtp.SendMail(addr, auth, s.cfg.User, []string{to}, []byte(msg))
}

func buildMIME(from, to, subject, htmlBody string) string {
	var sb strings.Builder
	sb.WriteString("MIME-Version: 1.0\r\n")
	sb.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	sb.WriteString(fmt.Sprintf("From: %s\r\n", from))
	sb.WriteString(fmt.Sprintf("To: %s\r\n", to))
	sb.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	sb.WriteString("\r\n")
	sb.WriteString(htmlBody)
	return sb.String()
}
