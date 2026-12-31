package db

import (
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"
)

// TextPtr converts a nullable *string to pgtype.Text.
func TextPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// TextVal converts a non-empty string to pgtype.Text.
func TextVal(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

// PtrFromText converts pgtype.Text to *string.
func PtrFromText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

// StrFromText converts pgtype.Text to string (empty when NULL).
func StrFromText(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

// JSONBytes normalizes nil/empty JSON payloads to `{}` so Postgres JSONB columns stay valid.
func JSONBytes(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return raw
}

// Float8Ptr converts *float64 to pgtype.Float8.
func Float8Ptr(v *float64) pgtype.Float8 {
	if v == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *v, Valid: true}
}

// PtrFromFloat8 converts pgtype.Float8 to *float64.
func PtrFromFloat8(v pgtype.Float8) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}
