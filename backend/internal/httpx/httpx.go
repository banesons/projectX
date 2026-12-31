package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// ErrorBody is the standard API error envelope.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// ErrorResponse wraps ErrorBody for JSON output.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// DomainError represents an HTTP-mappable business/validation error.
type DomainError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *DomainError) Error() string {
	return e.Code + ": " + e.Message
}

// NewError builds a DomainError.
func NewError(status int, code, message string, details ...any) *DomainError {
	var d any
	if len(details) > 0 {
		d = details[0]
	}
	return &DomainError{
		Status:  status,
		Code:    code,
		Message: message,
		Details: d,
	}
}

// WriteJSON writes a JSON response with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

// WriteError writes a standard JSON error envelope.
func WriteError(w http.ResponseWriter, status int, code, message string, details ...any) {
	var d any
	if len(details) > 0 {
		d = details[0]
	}
	WriteJSON(w, status, ErrorResponse{
		Error: ErrorBody{
			Code:    code,
			Message: message,
			Details: d,
		},
	})
}

// HandleError maps domain, pgx, and generic errors to consistent HTTP responses.
func HandleError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var domErr *DomainError
	if errors.As(err, &domErr) {
		WriteError(w, domErr.Status, domErr.Code, domErr.Message, domErr.Details)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "not_found", "requested resource was not found")
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			WriteError(w, http.StatusConflict, "conflict", "resource already exists", pgErr.ConstraintName)
			return
		case "23503":
			WriteError(w, http.StatusBadRequest, "invalid_reference", "referenced resource does not exist", pgErr.ConstraintName)
			return
		case "23514":
			WriteError(w, http.StatusBadRequest, "constraint_violation", pgErr.Message, pgErr.ConstraintName)
			return
		case "P0001":
			WriteError(w, http.StatusConflict, "immutable_violation", pgErr.Message)
			return
		}
	}
	WriteError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
}

// DecodeJSON decodes a bounded JSON request body into dst.
func DecodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return NewError(http.StatusBadRequest, "invalid_json", "request body is required")
	}
	limited := io.LimitReader(r.Body, maxBodyBytes)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return NewError(http.StatusBadRequest, "invalid_json", "malformed JSON request body", err.Error())
	}
	return nil
}

// ParseUUIDParam extracts and validates a UUID path parameter.
func ParseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	raw := r.PathValue(name)
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, NewError(http.StatusBadRequest, "invalid_uuid", "invalid UUID parameter: "+name)
	}
	return id, nil
}

// ParsePagination reads limit and offset query parameters with safe bounds.
func ParsePagination(r *http.Request, defaultLimit, maxLimit int32) (int32, int32) {
	limit := defaultLimit
	offset := int32(0)

	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = int32(n)
			if limit > maxLimit {
				limit = maxLimit
			}
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = int32(n)
		}
	}
	return limit, offset
}
