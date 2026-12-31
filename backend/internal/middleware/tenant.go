package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
)

// TenantAccessChecker verifies tenant membership and enabled modules.
type TenantAccessChecker interface {
	CheckTenantActive(ctx context.Context, tenantID uuid.UUID) (bool, error)
	CheckMembership(ctx context.Context, tenantID, userID uuid.UUID) (role string, active bool, err error)
	IsModuleEnabled(ctx context.Context, tenantID uuid.UUID, moduleKey string) (bool, error)
}

// RequireSuperAdmin restricts access to active platform super admins (core.platform_admins).
func RequireSuperAdmin() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "missing authenticated principal")
				return
			}
			if !p.IsSuperAdmin {
				httpx.WriteError(w, http.StatusForbidden, "super_admin_required", "platform super admin privileges are required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireTenant validates X-Tenant-ID and ensures the Principal is an active member of that tenant (or a platform super admin).
func RequireTenant(checker TenantAccessChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "missing authenticated principal")
				return
			}

			rawTenantID := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
			if rawTenantID == "" {
				httpx.WriteError(w, http.StatusBadRequest, "missing_tenant_id", "X-Tenant-ID header is required")
				return
			}
			tenantID, err := uuid.Parse(rawTenantID)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid_tenant_id", "X-Tenant-ID must be a valid UUID")
				return
			}

			if principal.IsSuperAdmin {
				active, err := checker.CheckTenantActive(r.Context(), tenantID)
				if err != nil {
					httpx.HandleError(w, err)
					return
				}
				if !active {
					httpx.WriteError(w, http.StatusForbidden, "tenant_access_denied", "tenant does not exist or is suspended")
					return
				}
				ctx := WithTenantContext(r.Context(), TenantContext{
					TenantID:     tenantID,
					UserID:       principal.UserID,
					Role:         "super_admin",
					IsSuperAdmin: true,
				})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			role, active, err := checker.CheckMembership(r.Context(), tenantID, principal.UserID)
			if err != nil {
				httpx.HandleError(w, err)
				return
			}
			if !active {
				httpx.WriteError(w, http.StatusForbidden, "tenant_access_denied", "active membership in tenant is required")
				return
			}

			ctx := WithTenantContext(r.Context(), TenantContext{
				TenantID: tenantID,
				UserID:   principal.UserID,
				Role:     role,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoles restricts access to members holding one of the specified roles (or super_admin).
func RequireRoles(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tc, ok := TenantFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusForbidden, "tenant_context_missing", "tenant context required")
				return
			}
			if tc.IsSuperAdmin || tc.Role == "super_admin" {
				next.ServeHTTP(w, r)
				return
			}
			if !slices.Contains(roles, tc.Role) {
				httpx.WriteError(w, http.StatusForbidden, "insufficient_role", "your tenant role is not permitted to perform this action")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireModule ensures the tenant has enabled the given vertical module in core.tenant_modules.
func RequireModule(moduleKey string, checker TenantAccessChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tc, ok := TenantFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusForbidden, "tenant_context_missing", "tenant context required")
				return
			}
			enabled, err := checker.IsModuleEnabled(r.Context(), tc.TenantID, moduleKey)
			if err != nil {
				httpx.HandleError(w, err)
				return
			}
			if !enabled {
				httpx.WriteError(w, http.StatusForbidden, "module_disabled", "module is not enabled for this tenant", moduleKey)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
