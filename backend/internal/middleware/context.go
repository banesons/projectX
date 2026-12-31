package middleware

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey string

const (
	principalKey ctxKey = "projectx_principal"
	tenantCtxKey ctxKey = "projectx_tenant_ctx"
)

// AuthClaims holds verified identity attributes extracted from a Supabase JWT.
type AuthClaims struct {
	AuthUserID uuid.UUID
	Email      string
	Phone      string
	Name       string
	Verified   bool
}

// Principal represents the resolved core.users identity for the current request.
type Principal struct {
	UserID       uuid.UUID
	AuthUserID   *uuid.UUID
	Name         string
	Mobile       *string
	Email        *string
	IsActive     bool
	IsVerified   bool
	IsSuperAdmin bool
}

// TenantContext represents the verified tenant membership for the current request.
type TenantContext struct {
	TenantID     uuid.UUID
	UserID       uuid.UUID
	Role         string
	IsSuperAdmin bool
}

// WithPrincipal stores Principal in ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// PrincipalFromContext retrieves Principal from ctx.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// WithTenantContext stores TenantContext in ctx.
func WithTenantContext(ctx context.Context, tc TenantContext) context.Context {
	return context.WithValue(ctx, tenantCtxKey, tc)
}

// TenantFromContext retrieves TenantContext from ctx.
func TenantFromContext(ctx context.Context) (TenantContext, bool) {
	tc, ok := ctx.Value(tenantCtxKey).(TenantContext)
	return tc, ok
}
