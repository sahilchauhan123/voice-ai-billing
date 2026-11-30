package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"bolobhai/internal/domain"
)

type loginRateLimiter struct {
	mu          sync.Mutex
	attempts    int
	lockedUntil time.Time
}

func (l *loginRateLimiter) IsLocked() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.lockedUntil.IsZero() && time.Now().Before(l.lockedUntil) {
		return true
	}
	if !l.lockedUntil.IsZero() && time.Now().After(l.lockedUntil) {
		l.lockedUntil = time.Time{}
		l.attempts = 0
	}
	return false
}

func (l *loginRateLimiter) RecordFailure() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.attempts++
	if l.attempts >= 5 {
		l.lockedUntil = time.Now().Add(15 * time.Minute)
	}
}

func (l *loginRateLimiter) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.attempts = 0
	l.lockedUntil = time.Time{}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func signSessionCookie(secret, shopID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(shopID))
	return shopID + "." + hex.EncodeToString(mac.Sum(nil))
}

func verifySessionCookie(secret, val string) bool {
	parts := strings.Split(val, ".")
	if len(parts) != 2 {
		return false
	}
	expected := signSessionCookie(secret, parts[0])
	return hmac.Equal([]byte(val), []byte(expected))
}

type statusCaptureWriter struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (w *statusCaptureWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCaptureWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

func (s *Server) withIdempotency(required bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" {
			if required {
				writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Idempotency-Key header is required")
				return
			}
			next(w, r)
			return
		}

		// For JSON bodies, compute body hash so mismatched retries return 409
		var bodyHash string
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			raw, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(raw))
			bodyHash = sha256Hex(raw)
		}

		if status, cachedBody, savedHash, ok, _ := s.repo.GetIdempotent(r.Context(), key); ok {
			if bodyHash != "" && savedHash != "" && bodyHash != savedHash {
				writeProblem(w, http.StatusConflict, "idempotency_conflict", "Idempotency Conflict", "Idempotency-Key reused with different payload")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Idempotent-Replay", "true")
			w.WriteHeader(status)
			_, _ = w.Write(cachedBody)
			return
		}

		cw := &statusCaptureWriter{ResponseWriter: w, status: http.StatusOK}
		next(cw, r)
		if cw.status >= 200 && cw.status < 300 {
			_ = s.repo.SetIdempotent(r.Context(), key, cw.status, cw.buf.Bytes(), bodyHash)
		}
	}
}

func (s *Server) requireConfirmation(action string, targetFn func(*http.Request) string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimSpace(r.Header.Get("X-Confirmation-Token"))
		if tok == "" {
			writeProblem(w, http.StatusPreconditionRequired, "confirmation_required", "Confirmation Required", "X-Confirmation-Token header is required")
			return
		}
		raw, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(raw))
		payloadHash := ""
		if len(bytes.TrimSpace(raw)) > 0 {
			payloadHash = sha256Hex(bytes.TrimSpace(raw))
		}
		targetID := targetFn(r)
		if err := s.repo.ValidateConfirmationToken(r.Context(), tok, action, targetID, payloadHash); err != nil {
			writeProblem(w, http.StatusForbidden, "confirmation_invalid", "Confirmation Invalid", "Confirmation token is invalid, expired, or payload mismatch")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("bolobhai_session")
		if err != nil || !verifySessionCookie(s.secret, c.Value) {
			if s.strictAuth {
				writeProblem(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Valid session cookie required")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) requireAuthStrict(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("bolobhai_session")
		if err != nil || !verifySessionCookie(s.secret, c.Value) {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Valid session cookie required")
			return
		}
		next(w, r)
	}
}

func mapDomainError(w http.ResponseWriter, err error) {
	switch err {
	case domain.ErrNotFound:
		writeProblem(w, http.StatusNotFound, "not_found", "Not Found", "Resource not found")
	case domain.ErrDraftExpired:
		writeProblem(w, http.StatusGone, "draft_expired", "Draft Expired", "Draft has expired after 24 hours idle")
	case domain.ErrValidationFailed:
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Invalid input or document state")
	case domain.ErrInvalidConfirm:
		writeProblem(w, http.StatusForbidden, "confirmation_invalid", "Confirmation Invalid", "Invalid confirmation token")
	default:
		writeProblem(w, http.StatusInternalServerError, "internal_error", "Internal Error", err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, status int, code, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"type":   "https://bolobhai.app/errors/" + code,
		"title":  title,
		"status": status,
		"detail": detail,
		"code":   code,
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, X-Confirmation-Token")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

