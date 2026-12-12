package main

import (
	"context"
	"encoding/base64"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"cold-call-assist/backend/internal/auth"
	"cold-call-assist/backend/internal/config"
	"cold-call-assist/backend/internal/database"
	"cold-call-assist/backend/internal/httpapi"
	gormstore "cold-call-assist/backend/internal/store/gorm"
	"cold-call-assist/backend/internal/telnyx"
)

func main() {
	// Loading .env is a local-development convenience. Deployed environments
	// should inject values through their platform's secret manager instead.
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal("access database connection: ", err)
	}
	defer sqlDB.Close()
	if err := sqlDB.PingContext(ctx); err != nil {
		log.Fatal("ping PostgreSQL: ", err)
	}
	if cfg.Environment == "development" {
		if err := database.Migrate(db); err != nil {
			log.Fatal("migrate database: ", err)
		}
	}

	var publicKey []byte
	if raw := os.Getenv("TELNYX_PUBLIC_KEY"); raw != "" {
		publicKey, err = base64.StdEncoding.DecodeString(raw)
		if err != nil || len(publicKey) != 32 {
			log.Fatal("TELNYX_PUBLIC_KEY must be a base64-encoded Ed25519 public key")
		}
	}
	phone := &telnyx.Client{
		APIKey: os.Getenv("TELNYX_API_KEY"), Number: os.Getenv("TELNYX_PHONE_NUMBER"), PublicKey: publicKey,
		BrowserConnection: os.Getenv("TELNYX_BROWSER_CONNECTION_ID"), VoiceApplication: os.Getenv("TELNYX_VOICE_APPLICATION_ID"),
		Credential: os.Getenv("TELNYX_CREDENTIAL_ID"), MessagingProfile: os.Getenv("TELNYX_MESSAGING_PROFILE_ID"),
		AssistModel: os.Getenv("TELNYX_ASSIST_MODEL"),
	}
	phoneUsers := make(map[string]bool)
	for _, email := range strings.Split(os.Getenv("TELNYX_ALLOWED_EMAILS"), ",") {
		if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
			phoneUsers[email] = true
		}
	}
	inviteCode := os.Getenv("WORKSPACE_INVITE_CODE")
	if len(phoneUsers) > 0 && (phone.VoiceReady() || phone.SMSReady()) && len(inviteCode) < 16 {
		log.Fatal("set WORKSPACE_INVITE_CODE to at least 16 characters before enabling Telnyx access")
	}
	api := httpapi.NewServer(
		gormstore.NewUserStore(db),
		auth.NewSessionManager(cfg.SessionSecret, cfg.JWTIssuer, cfg.JWTAudience, cfg.Environment != "development"),
		db, phone, phoneUsers, inviteCode,
	)
	go api.RunCoach(ctx)

	server := &http.Server{
		Addr:              cfg.ListenAddress,
		Handler:           httpapi.CORS(cfg.FrontendURL, api.Routes()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	slog.Info("API listening", "address", cfg.ListenAddress)
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("serve HTTP: ", err)
		}
	}()

	<-ctx.Done()
	shutdownContext, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		log.Fatal("shutdown HTTP server: ", err)
	}
}
