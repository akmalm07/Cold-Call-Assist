package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"cold-call-assist/backend/internal/store"
	"cold-call-assist/backend/internal/user"
)

const (
	minimumPasswordLength = 12
	bcryptCost            = 12
)

func (server *Server) register(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		user.Registration
		InviteCode string `json:"inviteCode"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Normalize()
	if server.inviteCode != "" && subtle.ConstantTimeCompare([]byte(server.inviteCode), []byte(input.InviteCode)) != 1 {
		errorResponse(writer, http.StatusForbidden, "enter the workspace invite code")
		return
	}
	if !validEmail(input.Email) || len(input.Password) < minimumPasswordLength || len(input.Name) > 120 {
		errorResponse(writer, http.StatusBadRequest, "provide a valid email, a password of at least 12 characters, and a name up to 120 characters")
		return
	}

	if _, err := server.users.FindByEmail(request.Context(), input.Email); err == nil {
		errorResponse(writer, http.StatusConflict, "an account already exists for this email")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		errorResponse(writer, http.StatusInternalServerError, "could not create account")
		return
	}

	account, err := newUser(input.Registration)
	if err != nil {
		errorResponse(writer, http.StatusInternalServerError, "could not create account")
		return
	}
	if err := server.users.Create(request.Context(), account); err != nil {
		errorResponse(writer, http.StatusInternalServerError, "could not create account")
		return
	}
	if err := server.sessions.Set(writer, account.ID); err != nil {
		errorResponse(writer, http.StatusInternalServerError, "could not create session")
		return
	}
	respondJSON(writer, http.StatusCreated, map[string]user.User{"user": account})
}

func (server *Server) login(writer http.ResponseWriter, request *http.Request) {
	var input user.Login
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Normalize()

	account, err := server.users.FindByEmail(request.Context(), input.Email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(input.Password)) != nil {
		errorResponse(writer, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if err := server.sessions.Set(writer, account.ID); err != nil {
		errorResponse(writer, http.StatusInternalServerError, "could not create session")
		return
	}
	respondJSON(writer, http.StatusOK, map[string]user.User{"user": account})
}

func (server *Server) logout(writer http.ResponseWriter, _ *http.Request) {
	server.sessions.Clear(writer)
	writer.WriteHeader(http.StatusNoContent)
}

func newUser(input user.Registration) (user.User, error) {
	rawID := make([]byte, 18)
	if _, err := rand.Read(rawID); err != nil {
		return user.User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcryptCost)
	if err != nil {
		return user.User{}, err
	}
	return user.User{
		ID:           base64.RawURLEncoding.EncodeToString(rawID),
		Email:        input.Email,
		Name:         input.Name,
		PasswordHash: string(hash),
	}, nil
}

func validEmail(email string) bool {
	local, domain, found := strings.Cut(email, "@")
	return found && local != "" && domain != "" && !strings.ContainsAny(email, " \t\r\n")
}
