package httpapi

import (
	"net/http"

	"cold-call-assist/backend/internal/auth"
	"cold-call-assist/backend/internal/store"
	"cold-call-assist/backend/internal/telnyx"

	"gorm.io/gorm"
)

type Server struct {
	users      store.UserStore
	sessions   *auth.SessionManager
	db         *gorm.DB
	phone      *telnyx.Client
	phoneUsers map[string]bool
	inviteCode string
}

func NewServer(users store.UserStore, sessions *auth.SessionManager, db *gorm.DB, phone *telnyx.Client, phoneUsers map[string]bool, inviteCode string) *Server {
	return &Server{users: users, sessions: sessions, db: db, phone: phone, phoneUsers: phoneUsers, inviteCode: inviteCode}
}

func (server *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", server.health)
	mux.HandleFunc("POST /api/v1/auth/register", server.register)
	mux.HandleFunc("POST /api/v1/auth/login", server.login)
	mux.HandleFunc("POST /api/v1/auth/logout", server.logout)
	mux.HandleFunc("GET /api/v1/users/me", server.me)
	mux.HandleFunc("DELETE /api/v1/users/me", server.deleteMe)
	mux.HandleFunc("GET /api/v1/calling", server.callingStatus)
	mux.HandleFunc("GET /api/v1/calls", server.listCalls)
	mux.HandleFunc("POST /api/v1/calls", server.createCall)
	mux.HandleFunc("GET /api/v1/calls/{id}", server.getCall)
	mux.HandleFunc("POST /api/v1/calls/{id}/review", server.reviewCall)
	mux.HandleFunc("POST /api/v1/calls/{id}/capture", server.captureCall)
	mux.HandleFunc("POST /api/v1/calls/{id}/end", server.endCall)
	mux.HandleFunc("POST /api/v1/calls/{id}/sms", server.followUp)
	mux.HandleFunc("GET /api/v1/calls/{id}/recording", server.recording)
	mux.HandleFunc("POST /api/v1/telnyx/webhook", server.telnyxWebhook)
	return mux
}

func (server *Server) health(writer http.ResponseWriter, _ *http.Request) {
	respondJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
}
