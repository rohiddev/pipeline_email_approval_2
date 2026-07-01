package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/email"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/handler"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/harness"
	"github.com/rohiddev/pipeline-email-approval-2/approval-service/internal/store"
)

func main() {
	cfg := loadConfig()

	db, err := store.NewSQLiteStore(cfg.Store.SQLitePath)
	if err != nil {
		log.Fatalf("store init failed: %v", err)
	}

	mailer := email.NewSender(email.Config{
		Host:     cfg.SMTP.Host,
		Port:     cfg.SMTP.Port,
		User:     cfg.SMTP.User,
		Password: envOrConfig(cfg.SMTP.Password, "SMTP_PASSWORD"),
		From:     cfg.SMTP.From,
	})

	harnessCli := harness.NewClient(harness.Config{
		Pipeline2WebhookURL: cfg.Harness.Pipeline2WebhookURL,
		APIKey:              envOrConfig(cfg.Harness.APIKey, "HARNESS_API_KEY"),
	})

	signingSecret := envOrConfig(cfg.Token.SigningSecret, "TOKEN_SIGNING_SECRET")
	apiKey := envOrConfig(cfg.Server.APIKey, "APPROVAL_SERVICE_API_KEY")

	hcfg := handler.Config{
		PublicBaseURL:  cfg.Server.PublicBaseURL,
		SigningSecret:  signingSecret,
		NormalTTLHours: cfg.Token.NormalTTLHours,
		HighTTLHours:   cfg.Token.HighTTLHours,
		APIKey:         apiKey,
	}

	r := gin.Default()

	// Internal API — called by Harness pipeline (authenticated by X-Api-Key header)
	api := r.Group("/api", handler.AuthMiddleware(apiKey))
	{
		requestHandler := handler.NewRequestHandler(db, mailer, hcfg)
		api.POST("/request", requestHandler.Create)
		api.GET("/request/:id/status", requestHandler.Status)
	}

	// Public endpoints — manager clicks these from their email (token auth only)
	r.GET("/approve/:token", handler.NewApproveHandler(db, harnessCli, hcfg).Handle)
	r.GET("/reject/:token",  handler.NewRejectHandler(db, mailer, hcfg).Handle)

	// Health check
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	addr := ":" + cfg.Server.Port
	log.Printf("approval-service listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func envOrConfig(configVal, envKey string) string {
	if v := os.Getenv(envKey); v != "" {
		return v
	}
	return configVal
}
