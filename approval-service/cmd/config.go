package main

import (
	"log"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Server struct {
		Port          string `yaml:"port"`
		PublicBaseURL string `yaml:"publicBaseUrl"`
		APIKey        string `yaml:"apiKey"`
	} `yaml:"server"`

	Token struct {
		NormalTTLHours int    `yaml:"normalTTLHours"`
		HighTTLHours   int    `yaml:"highTTLHours"`
		SigningSecret  string `yaml:"signingSecret"`
	} `yaml:"token"`

	Store struct {
		SQLitePath string `yaml:"sqlitePath"`
	} `yaml:"store"`

	SMTP struct {
		Host     string `yaml:"host"`
		Port     int    `yaml:"port"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
		From     string `yaml:"from"`
	} `yaml:"smtp"`

	Harness struct {
		Pipeline2WebhookURL string `yaml:"pipeline2WebhookUrl"`
		APIKey              string `yaml:"apiKey"`
	} `yaml:"harness"`
}

func loadConfig() *AppConfig {
	path := os.Getenv("CONFIG_PATH")
	if path == "" {
		path = "./config.yaml"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("cannot read config at %s: %v", path, err)
	}

	var cfg AppConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		log.Fatalf("cannot parse config: %v", err)
	}

	// Override server port from env if set
	if p := os.Getenv("PORT"); p != "" {
		cfg.Server.Port = p
	}
	if cfg.Server.Port == "" {
		cfg.Server.Port = "8080"
	}

	// Override SMTP port from env if set
	if p := os.Getenv("SMTP_PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			cfg.SMTP.Port = n
		}
	}
	if cfg.SMTP.Port == 0 {
		cfg.SMTP.Port = 587
	}

	// Defaults for TTL
	if cfg.Token.NormalTTLHours == 0 {
		cfg.Token.NormalTTLHours = 48
	}
	if cfg.Token.HighTTLHours == 0 {
		cfg.Token.HighTTLHours = 24
	}

	return &cfg
}
