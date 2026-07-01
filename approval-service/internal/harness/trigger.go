package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// Config holds Harness client settings.
type Config struct {
	Pipeline2WebhookURL string
	APIKey              string
}

// Client fires Harness pipeline triggers via custom webhook.
type Client struct {
	cfg    Config
	http   *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 15 * time.Second},
	}
}

// Pipeline2Payload is the JSON body POSTed to the Harness custom webhook trigger.
// All fields become available in Pipeline 2 as <+trigger.payload.FIELD>.
type Pipeline2Payload struct {
	UserName        string `json:"userName"`
	UserEmail       string `json:"userEmail"`
	UserDisplayName string `json:"userDisplayName"`
	ADGroupName     string `json:"adGroupName"`
	RequestID       string `json:"requestId"`
	ApprovedBy      string `json:"approvedBy"`
	ApprovedAt      string `json:"approvedAt"`
}

// TriggerPipeline2 POSTs the approval payload to the Harness custom webhook URL,
// which fires Pipeline 2 (adgroup_add_execute).
func (c *Client) TriggerPipeline2(payload Pipeline2Payload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, c.cfg.Pipeline2WebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("X-Api-Key", c.cfg.APIKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("POST webhook: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	log.Printf("Harness webhook response: status=%d body=%s", resp.StatusCode, string(respBytes))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("harness webhook returned %d: %s", resp.StatusCode, string(respBytes))
	}

	return nil
}
