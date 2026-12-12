package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Environment   string
	ListenAddress string
	FrontendURL   *url.URL
	DatabaseURL   string
	SessionSecret string
	JWTIssuer     string
	JWTAudience   string
}

func Load() (Config, error) {
	config := Config{
		Environment:   value("APP_ENV", "development"),
		ListenAddress: listenAddress(),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		JWTIssuer:     os.Getenv("JWT_ISSUER"),
		JWTAudience:   os.Getenv("JWT_AUDIENCE"),
	}

	for key, value := range map[string]string{
		"DATABASE_URL":   config.DatabaseURL,
		"SESSION_SECRET": config.SessionSecret,
		"JWT_ISSUER":     config.JWTIssuer,
		"JWT_AUDIENCE":   config.JWTAudience,
	} {
		if value == "" {
			return Config{}, fmt.Errorf("missing required environment variable: %s", key)
		}
	}

	frontendURL, err := url.ParseRequestURI(os.Getenv("FRONTEND_URL"))
	if err != nil || frontendURL.Scheme == "" || frontendURL.Host == "" {
		return Config{}, fmt.Errorf("FRONTEND_URL must be an absolute URL")
	}
	config.FrontendURL = frontendURL

	if config.Environment != "development" && config.Environment != "staging" && config.Environment != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development, staging, or production")
	}

	return config, nil
}

func value(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func listenAddress() string {
	if address := strings.TrimSpace(os.Getenv("LISTEN_ADDRESS")); address != "" {
		return address
	}
	return ":" + value("PORT", "8080")
}
