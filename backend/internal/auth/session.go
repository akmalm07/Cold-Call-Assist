package auth

import (
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type SessionManager struct {
	secret           []byte
	issuer, audience string
	secure           bool
}

func NewSessionManager(secret, issuer, audience string, secure bool) *SessionManager {
	return &SessionManager{secret: []byte(secret), issuer: issuer, audience: audience, secure: secure}
}

func (s *SessionManager) Set(w http.ResponseWriter, userID string) error {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": userID, "iss": s.issuer, "aud": s.audience, "exp": time.Now().Add(24 * time.Hour).Unix()}).SignedString(s.secret)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secure,
		MaxAge:   int((24 * time.Hour).Seconds()),
	})
	return nil
}

func (s *SessionManager) UserID(r *http.Request) (string, bool) {
	cookie, err := r.Cookie("session")
	if err != nil {
		return "", false
	}
	claims := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(cookie.Value, claims, func(t *jwt.Token) (any, error) { return s.secret, nil }, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(s.issuer), jwt.WithAudience(s.audience))
	if err != nil || !token.Valid {
		return "", false
	}
	id, ok := claims["sub"].(string)
	return id, ok
}

func (s *SessionManager) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secure, MaxAge: -1})
}
