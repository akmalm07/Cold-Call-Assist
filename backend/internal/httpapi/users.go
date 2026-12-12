package httpapi

import (
	"errors"
	"net/http"

	"cold-call-assist/backend/internal/store"
)

func (server *Server) me(writer http.ResponseWriter, request *http.Request) {
	id, ok := server.sessions.UserID(request)
	if !ok {
		errorResponse(writer, http.StatusUnauthorized, "authentication required")
		return
	}

	account, err := server.users.FindByID(request.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		errorResponse(writer, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		errorResponse(writer, http.StatusInternalServerError, "could not load user")
		return
	}
	respondJSON(writer, http.StatusOK, account)
}

func (server *Server) deleteMe(writer http.ResponseWriter, request *http.Request) {
	id, ok := server.sessions.UserID(request)
	if !ok {
		errorResponse(writer, http.StatusUnauthorized, "authentication required")
		return
	}
	if err := server.users.Delete(request.Context(), id); err != nil && !errors.Is(err, store.ErrNotFound) {
		errorResponse(writer, http.StatusInternalServerError, "could not delete account")
		return
	}
	server.sessions.Clear(writer)
	writer.WriteHeader(http.StatusNoContent)
}
