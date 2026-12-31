package core

import (
	"net/http"
	"strconv"
	"strings"

	"projectx/backend/internal/httpx"
	"projectx/backend/internal/middleware"
)

// Handler exposes HTTP endpoints for core identity, tenancy, memberships, modules, and audit logs.
type Handler struct {
	svc *Service
}

// NewHandler constructs a core Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts core routes onto mux.
func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	authMW func(http.Handler) http.Handler,
	tenantMW func(http.Handler) http.Handler,
) {
	// User-scoped routes (no X-Tenant-ID required)
	mux.Handle("GET /v1/me", authMW(http.HandlerFunc(h.bootstrap)))
	mux.Handle("GET /api/v1/me", authMW(http.HandlerFunc(h.bootstrap)))
	mux.Handle("GET /api/v1/core/bootstrap", authMW(http.HandlerFunc(h.bootstrap)))
	mux.Handle("GET /api/v1/core/me", authMW(http.HandlerFunc(h.getMe)))
	mux.Handle("PATCH /api/v1/core/me", authMW(http.HandlerFunc(h.updateMe)))
	mux.Handle("GET /api/v1/core/tenants", authMW(http.HandlerFunc(h.listTenants)))
	mux.Handle("POST /api/v1/core/tenants", authMW(http.HandlerFunc(h.createTenant)))
	for _, prefix := range []string{"/v1", "/api/v1"} {
		mux.HandleFunc("GET "+prefix+"/public/invites/{code}", h.getPublicInvite)
		mux.Handle("POST "+prefix+"/core/invites/{code}/redeem", authMW(http.HandlerFunc(h.redeemUnitInvite)))
	}

	// Tenant-scoped routes
	withTenant := func(next http.HandlerFunc, roles ...string) http.Handler {
		if len(roles) > 0 {
			return authMW(tenantMW(middleware.RequireRoles(roles...)(next)))
		}
		return authMW(tenantMW(next))
	}

	mux.Handle("GET /api/v1/core/tenants/current", withTenant(h.getCurrentTenant))
	mux.Handle("PATCH /api/v1/core/tenants/current", withTenant(h.updateCurrentTenant, "owner", "admin"))
	mux.Handle("PATCH /v1/core/tenants/current", withTenant(h.updateCurrentTenant, "owner", "admin"))
	mux.Handle("GET /api/v1/core/users/lookup", withTenant(h.lookupUser, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/core/memberships", withTenant(h.listMemberships, "owner", "admin", "manager"))
	mux.Handle("PUT /api/v1/core/memberships", withTenant(h.upsertMembership, "owner", "admin"))
	mux.Handle("GET /api/v1/core/modules", withTenant(h.listModules))
	mux.Handle("PUT /api/v1/core/modules", withTenant(h.upsertModule, "owner", "admin"))
	mux.Handle("GET /api/v1/core/audit-logs", withTenant(h.listAuditLogs, "owner", "admin", "manager"))

	// Core Spatial Units, Unit Memberships & Push Subscriptions (mounted at both /v1/core/* and /api/v1/core/*)
	for _, prefix := range []string{"/v1/core", "/api/v1/core"} {
		mux.Handle("GET "+prefix+"/dashboard", withTenant(h.getDashboard))
		mux.Handle("GET "+prefix+"/units", withTenant(h.listUnits))
		mux.Handle("POST "+prefix+"/units", withTenant(h.createUnit, "owner", "admin"))
		mux.Handle("GET "+prefix+"/units/template", withTenant(h.downloadUnitsTemplate))
		mux.Handle("POST "+prefix+"/units/bulk", withTenant(h.bulkUpsertUnits, "owner", "admin"))
		mux.Handle("POST "+prefix+"/units/import", withTenant(h.importUnits, "owner", "admin"))
		mux.Handle("GET "+prefix+"/units/{unit_id}", withTenant(h.getUnit))
		mux.Handle("PATCH "+prefix+"/units/{unit_id}", withTenant(h.updateUnit))
		mux.Handle("DELETE "+prefix+"/units/{unit_id}", withTenant(h.deleteUnit, "owner", "admin"))
		mux.Handle("GET "+prefix+"/units/{unit_id}/memberships", withTenant(h.listUnitMemberships))
		mux.Handle("PUT "+prefix+"/units/{unit_id}/memberships", withTenant(h.upsertUnitMembership))
		mux.Handle("DELETE "+prefix+"/units/{unit_id}/memberships/{user_id}", withTenant(h.deleteUnitMembership))
		mux.Handle("GET "+prefix+"/my-units", withTenant(h.listMyUnits))
		mux.Handle("POST "+prefix+"/units/{unit_id}/invites", withTenant(h.createUnitInvite))
		mux.Handle("GET "+prefix+"/units/{unit_id}/invites", withTenant(h.listUnitInvites))
		mux.Handle("DELETE "+prefix+"/invites/{invite_id}", withTenant(h.revokeUnitInvite))

		mux.Handle("GET "+prefix+"/push-subscriptions/vapid-key", withTenant(h.getVAPIDKey))
		mux.Handle("POST "+prefix+"/push-subscriptions", withTenant(h.upsertPushSubscription))
		mux.Handle("DELETE "+prefix+"/push-subscriptions", withTenant(h.deletePushSubscription))
		mux.Handle("POST "+prefix+"/push-subscriptions/test", withTenant(h.testPushSubscription))
	}

	// Platform Super Admin routes (mounted at both /v1/admin/* and /api/v1/admin/*)
	withSuper := func(next http.HandlerFunc) http.Handler {
		return authMW(middleware.RequireSuperAdmin()(next))
	}
	for _, prefix := range []string{"/v1/admin", "/api/v1/admin"} {
		mux.Handle("GET "+prefix+"/tenants", withSuper(h.adminListTenants))
		mux.Handle("POST "+prefix+"/tenants", withSuper(h.createTenant))
		mux.Handle("PATCH "+prefix+"/tenants/{tenant_id}", withSuper(h.adminUpdateTenant))
		mux.Handle("PUT "+prefix+"/tenants/{tenant_id}/modules/{module_key}", withSuper(h.adminUpsertTenantModule))
		mux.Handle("GET "+prefix+"/platform-admins", withSuper(h.listPlatformAdmins))
		mux.Handle("POST "+prefix+"/platform-admins", withSuper(h.grantPlatformAdmin))
		mux.Handle("DELETE "+prefix+"/platform-admins/{user_id}", withSuper(h.revokePlatformAdmin))
	}
}

func (h *Handler) bootstrap(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	res, err := h.svc.Bootstrap(r.Context(), p.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) lookupUser(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.LookupUser(r.Context(), r.URL.Query().Get("mobile"), r.URL.Query().Get("email"))
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) getMe(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	u, err := h.svc.GetMe(r.Context(), p.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	var req UpdateProfileRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	u, err := h.svc.UpdateProfile(r.Context(), p.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) listTenants(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	tenants, err := h.svc.ListUserTenants(r.Context(), p.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func (h *Handler) createTenant(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	var req CreateTenantRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	tenant, err := h.svc.CreateTenant(r.Context(), p.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, tenant)
}

func (h *Handler) getCurrentTenant(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	tenant, err := h.svc.GetTenant(r.Context(), tc.TenantID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	tenant.MemberRole = tc.Role
	httpx.WriteJSON(w, http.StatusOK, tenant)
}

func (h *Handler) updateCurrentTenant(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req UpdateTenantRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	tenant, err := h.svc.UpdateCurrentTenant(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	tenant.MemberRole = tc.Role
	httpx.WriteJSON(w, http.StatusOK, tenant)
}

func (h *Handler) listMemberships(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	items, err := h.svc.ListMemberships(r.Context(), tc.TenantID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"memberships": items})
}

func (h *Handler) upsertMembership(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req UpsertMembershipRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	item, err := h.svc.UpsertMembership(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listModules(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	items, err := h.svc.ListModules(r.Context(), tc.TenantID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"modules": items})
}

func (h *Handler) upsertModule(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req UpsertModuleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	item, err := h.svc.UpsertModule(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	items, err := h.svc.ListAuditLogs(r.Context(), tc.TenantID, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"audit_logs": items})
}

func (h *Handler) adminListTenants(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.AdminListTenants(r.Context())
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tenants": items})
}

func (h *Handler) adminUpdateTenant(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	tenantID, err := httpx.ParseUUIDParam(r, "tenant_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req AdminUpdateTenantRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.AdminUpdateTenant(r.Context(), p.UserID, tenantID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) adminUpsertTenantModule(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	tenantID, err := httpx.ParseUUIDParam(r, "tenant_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req AdminModuleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpsertModule(r.Context(), tenantID, p.UserID, UpsertModuleRequest{
		ModuleKey: r.PathValue("module_key"),
		IsEnabled: req.IsEnabled,
		Config:    req.Config,
	})
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listPlatformAdmins(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListPlatformAdmins(r.Context())
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"platform_admins": items})
}

func (h *Handler) grantPlatformAdmin(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	var req GrantPlatformAdminRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GrantPlatformAdmin(r.Context(), p.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) revokePlatformAdmin(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	targetID, err := httpx.ParseUUIDParam(r, "user_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.RevokePlatformAdmin(r.Context(), p.UserID, targetID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listUnits(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 200, 1000)
	q := r.URL.Query()
	bt := q.Get("block_tower")
	fl := q.Get("floor")
	om := q.Get("occupancy_mode")
	sr := q.Get("search")
	if sr == "" {
		sr = q.Get("q")
	}
	items, err := h.svc.ListUnits(r.Context(), tc.TenantID, &bt, &fl, &om, &sr, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"units": items})
}

func (h *Handler) createUnit(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateUnitRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateUnit(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) getUnit(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GetUnit(r.Context(), tc.TenantID, unitID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) updateUnit(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpdateUnitRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpdateUnit(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) deleteUnit(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	if err := h.svc.DeleteUnit(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID); err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *Handler) bulkUpsertUnits(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req BulkUnitsRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.BulkUpsertUnits(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) importUnits(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // 10 MiB max upload
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_multipart", "multipart form upload with 'file' field is required")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "missing_file", "form field 'file' (.xlsx or .csv) is required")
		return
	}
	defer func() { _ = file.Close() }()

	dryRunStr := strings.TrimSpace(r.URL.Query().Get("dryRun"))
	if dryRunStr == "" {
		dryRunStr = strings.TrimSpace(r.FormValue("dryRun"))
	}
	if dryRunStr == "" {
		dryRunStr = strings.TrimSpace(r.FormValue("dry_run"))
	}
	dryRun, _ := strconv.ParseBool(dryRunStr)

	res, err := h.svc.ImportUnitsFromReader(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, header.Filename, file, dryRun)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) downloadUnitsTemplate(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	data, contentType, filename, err := h.svc.GenerateUnitsTemplate(format)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) listUnitMemberships(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListUnitMemberships(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"memberships": items})
}

func (h *Handler) listMyUnits(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	items, err := h.svc.ListUserUnitMemberships(r.Context(), tc.TenantID, tc.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"units": items})
}

func (h *Handler) upsertUnitMembership(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpsertUnitMembershipRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpsertUnitMembership(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) deleteUnitMembership(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	targetUserID, err := httpx.ParseUUIDParam(r, "user_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	if err := h.svc.DeleteUnitMembership(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID, targetUserID); err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *Handler) getVAPIDKey(w http.ResponseWriter, _ *http.Request) {
	key := h.svc.VAPIDPublicKey()
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"enabled":    key != "",
		"public_key": key,
	})
}

func (h *Handler) upsertPushSubscription(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req UpsertPushSubscriptionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpsertPushSubscription(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) deletePushSubscription(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	endpoint := strings.TrimSpace(r.URL.Query().Get("endpoint"))
	if endpoint == "" && r.ContentLength != 0 {
		var req DeletePushSubscriptionRequest
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.HandleError(w, err)
			return
		}
		endpoint = req.Endpoint
	}
	if err := h.svc.DeletePushSubscription(r.Context(), tc.TenantID, tc.UserID, endpoint); err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *Handler) testPushSubscription(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	res, err := h.svc.SendTestPushNotification(r.Context(), tc.TenantID, tc.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createUnitInvite(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req CreateUnitInviteRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	inv, err := h.svc.CreateUnitInvite(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, inv)
}

func (h *Handler) listUnitInvites(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	unitID, err := httpx.ParseUUIDParam(r, "unit_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListUnitInvites(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, unitID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"invites": items})
}

func (h *Handler) revokeUnitInvite(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	inviteID, err := httpx.ParseUUIDParam(r, "invite_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	inv, err := h.svc.RevokeUnitInvite(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, inviteID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, inv)
}

func (h *Handler) getPublicInvite(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.GetPublicUnitInvite(r.Context(), r.PathValue("code"))
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) redeemUnitInvite(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	res, err := h.svc.RedeemUnitInvite(r.Context(), p.UserID, r.PathValue("code"))
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) getDashboard(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	res, err := h.svc.GetWorkspaceDashboard(r.Context(), tc.TenantID, tc.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
