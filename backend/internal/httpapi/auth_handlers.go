package httpapi

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"personalfinance/backend/internal/auth"
)

type loginRequest struct {
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type sessionResponse struct {
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	client := clientAddr(r)
	if ok, wait := s.Limiter.Allow(client); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		writeError(w, http.StatusTooManyRequests, codeRateLimited, "too many failed login attempts; try again later")
		return
	}

	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "password is required")
		return
	}

	token, sess, err := s.Auth.Login(r.Context(), req.Password)
	switch {
	case err == nil:
		s.Limiter.Success(client)
		writeJSON(w, http.StatusOK, loginResponse{Token: token, ExpiresAt: sess.ExpiresAt})
	case errors.Is(err, auth.ErrInvalidCredentials):
		s.Limiter.Failure(client)
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "invalid password")
	case errors.Is(err, auth.ErrPasswordNotSet):
		// Same response as a wrong password; the hint goes to the server log only.
		s.Limiter.Failure(client)
		s.Logger.WarnContext(r.Context(), "login attempted before a password was set; run set-password")
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "invalid password")
	default:
		s.internalError(w, r, err)
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.Logout(r.Context(), authFrom(r).token); err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// logoutAll signs out every device, this one included.
func (s *server) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.Auth.LogoutAll(r.Context()); err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) session(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, sessionResponse{ExpiresAt: authFrom(r).session.ExpiresAt})
}
