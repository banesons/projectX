package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
)

// IdempotencyRecord holds a stored idempotent HTTP response.
type IdempotencyRecord struct {
	RequestHash    string
	ResponseStatus int
	ResponseBody   []byte
}

// IdempotencyStore persists and retrieves idempotent responses per tenant + method + path + key.
type IdempotencyStore interface {
	GetIdempotencyRecord(ctx context.Context, tenantID uuid.UUID, method, path, key string) (*IdempotencyRecord, error)
	SaveIdempotencyRecord(ctx context.Context, tenantID, actorUserID uuid.UUID, method, path, key, requestHash string, status int, body []byte) error
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (rw *responseRecorder) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseRecorder) Write(p []byte) (int, error) {
	if rw.status == 0 {
		rw.status = http.StatusOK
	}
	rw.body.Write(p)
	return rw.ResponseWriter.Write(p)
}

// RequireIdempotency enforces Idempotency-Key headers on critical mutation endpoints (e.g. order/bill creation).
func RequireIdempotency(store IdempotencyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tc, ok := TenantFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusForbidden, "tenant_context_missing", "tenant context required")
				return
			}
			key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
			if key == "" {
				httpx.WriteError(w, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key header is required for this endpoint")
				return
			}
			if len(key) > 128 {
				httpx.WriteError(w, http.StatusBadRequest, "idempotency_key_invalid", "Idempotency-Key must be 128 characters or fewer")
				return
			}

			var rawBody []byte
			if r.Body != nil {
				var err error
				rawBody, err = io.ReadAll(io.LimitReader(r.Body, 1<<20))
				if err != nil {
					httpx.WriteError(w, http.StatusBadRequest, "invalid_body", "failed to read request body")
					return
				}
				_ = r.Body.Close()
				r.Body = io.NopCloser(bytes.NewReader(rawBody))
			}

			sum := sha256.Sum256(rawBody)
			reqHash := hex.EncodeToString(sum[:])
			routePath := r.URL.Path

			existing, err := store.GetIdempotencyRecord(r.Context(), tc.TenantID, r.Method, routePath, key)
			if err != nil {
				httpx.HandleError(w, err)
				return
			}
			if existing != nil {
				if existing.RequestHash != reqHash {
					httpx.WriteError(w, http.StatusConflict, "idempotency_payload_mismatch", "Idempotency-Key was already used with a different request payload")
					return
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("X-Idempotent-Replay", "true")
				w.WriteHeader(existing.ResponseStatus)
				_, _ = w.Write(existing.ResponseBody)
				return
			}

			rec := &responseRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)

			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			if status >= 200 && status < 500 && len(rec.body.Bytes()) > 0 {
				_ = store.SaveIdempotencyRecord(
					r.Context(),
					tc.TenantID,
					tc.UserID,
					r.Method,
					routePath,
					key,
					reqHash,
					status,
					rec.body.Bytes(),
				)
			}
		})
	}
}
