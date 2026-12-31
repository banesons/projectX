package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
	"projectx/backend/internal/middleware"
)

// Handler exposes HTTP endpoints for the Gate Management vertical.
type Handler struct {
	svc *Service
}

// NewHandler constructs a gate Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts gate routes behind auth, tenant, and module enforcement.
func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	authMW func(http.Handler) http.Handler,
	tenantMW func(http.Handler) http.Handler,
	checker middleware.TenantAccessChecker,
) {
	gateMW := middleware.RequireModule("gate", checker)
	guard := func(next http.HandlerFunc, roles ...string) http.Handler {
		hChain := middleware.RequireRoles(roles...)(next)
		return authMW(tenantMW(gateMW(hChain)))
	}

	mux.Handle("POST /api/v1/gate/sites", guard(h.createSite, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/gate/sites", guard(h.listSites, "owner", "admin", "manager", "guard", "host", "viewer"))

	mux.Handle("POST /api/v1/gate/gates", guard(h.createGate, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/gate/sites/{site_id}/gates", guard(h.listGates, "owner", "admin", "manager", "guard", "host", "viewer"))

	mux.Handle("POST /api/v1/gate/destinations", guard(h.createDestination, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/gate/sites/{site_id}/destinations", guard(h.listDestinations, "owner", "admin", "manager", "guard", "host", "viewer"))

	mux.Handle("POST /api/v1/gate/passes", guard(h.createPass, "owner", "admin", "manager", "guard", "host"))
	mux.Handle("GET /api/v1/gate/passes", guard(h.listPasses, "owner", "admin", "manager", "guard", "host", "viewer"))
	mux.Handle("GET /api/v1/gate/passes/by-code/{pass_code}", guard(h.getPassByCode, "owner", "admin", "manager", "guard", "host", "viewer"))
	mux.Handle("GET /api/v1/gate/passes/{pass_id}", guard(h.getPass, "owner", "admin", "manager", "guard", "host", "viewer"))
	mux.HandleFunc("GET /api/v1/public/passes/{pass_id}", h.getPublicPass)
	mux.Handle("POST /api/v1/gate/passes/{pass_id}/approve", guard(h.approvePass, "owner", "admin", "manager", "host", "viewer"))
	mux.Handle("POST /api/v1/gate/passes/{pass_id}/reject", guard(h.rejectPass, "owner", "admin", "manager", "host", "viewer"))
	mux.Handle("POST /api/v1/gate/passes/{pass_id}/cancel", guard(h.cancelPass, "owner", "admin", "manager", "host", "guard"))
	mux.Handle("POST /api/v1/gate/passes/{pass_id}/check-in", guard(h.checkIn, "owner", "admin", "manager", "guard"))
	mux.Handle("POST /api/v1/gate/passes/{pass_id}/check-out", guard(h.checkOut, "owner", "admin", "manager", "guard"))

	mux.Handle("GET /api/v1/gate/events", guard(h.listEvents, "owner", "admin", "manager", "guard", "host", "viewer"))

	// SSE query-token adapter so native EventSource (?access_token=...&tenant_id=...) also works
	sseQueryAuthAdapter := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				if tok := strings.TrimSpace(r.URL.Query().Get("access_token")); tok != "" {
					r.Header.Set("Authorization", "Bearer "+tok)
				}
			}
			if r.Header.Get("X-Tenant-ID") == "" {
				if tid := strings.TrimSpace(r.URL.Query().Get("tenant_id")); tid != "" {
					r.Header.Set("X-Tenant-ID", tid)
				}
			}
			next.ServeHTTP(w, r)
		})
	}

	withSuper := func(next http.HandlerFunc) http.Handler {
		return authMW(middleware.RequireSuperAdmin()(next))
	}

	// Gate v2 Zero-OTP & Dual QR Routes (mounted at both /v1 and /api/v1)
	for _, prefix := range []string{"/v1", "/api/v1"} {
		mux.Handle("PATCH "+prefix+"/gate/sites/{site_id}", guard(h.updateSite, "owner", "admin", "manager"))
		mux.Handle("GET "+prefix+"/gate/sites/{site_id}/summary", guard(h.getSiteSummary, "owner", "admin", "manager", "guard", "host", "viewer"))
		mux.Handle("GET "+prefix+"/gate/gates/{gate_id}/qr-token", guard(h.getGateQRToken, "owner", "admin", "manager", "guard"))
		mux.Handle("GET "+prefix+"/gate/notifications/stream", sseQueryAuthAdapter(guard(h.streamNotifications, "owner", "admin", "manager", "guard", "host", "viewer")))
		mux.Handle("GET "+prefix+"/gate/my-passes", guard(h.listMyPasses, "owner", "admin", "manager", "guard", "host", "viewer"))

		mux.Handle("POST "+prefix+"/gate/passes/{pass_id}/decide", guard(h.decidePass, "owner", "admin", "manager", "host", "viewer"))
		mux.Handle("POST "+prefix+"/gate/passes/{pass_id}/photo", guard(h.uploadPassPhoto, "owner", "admin", "manager", "guard"))
		mux.Handle("POST "+prefix+"/gate/passes/preapprove", guard(h.preApprovePass, "owner", "admin", "manager", "host", "viewer"))
		mux.Handle("POST "+prefix+"/gate/passes/verify-code", guard(h.verifyCodeGuard, "owner", "admin", "manager", "guard"))
		mux.Handle("POST "+prefix+"/gate/passes/frequent-staff", guard(h.createFrequentStaff, "owner", "admin", "manager", "host", "viewer"))
		mux.Handle("PUT "+prefix+"/gate/passes/{pass_id}/units", guard(h.setFrequentStaffUnits, "owner", "admin", "manager", "host", "viewer"))
		mux.Handle("GET "+prefix+"/gate/frequent-staff/{pass_id}/units", guard(h.listPassUnits, "owner", "admin", "manager", "guard", "host", "viewer"))

		// Society Admin Visitor Data Export Requests
		mux.Handle("POST "+prefix+"/gate/export-requests", guard(h.submitExportRequest, "owner", "admin", "manager"))
		mux.Handle("GET "+prefix+"/gate/export-requests", guard(h.listTenantExportRequests, "owner", "admin", "manager"))

		// Platform Super Admin Visitor Export Review & CSV Fulfillment
		mux.Handle("GET "+prefix+"/admin/gate-export-requests", withSuper(h.adminListExportRequests))
		mux.Handle("POST "+prefix+"/admin/gate-export-requests/{request_id}/decision", withSuper(h.adminDecideExportRequest))
		mux.Handle("GET "+prefix+"/admin/gate-export-requests/{request_id}/download", withSuper(h.adminDownloadExportCSV))

		// Public Zero-OTP Visitor Gate Endpoints (no auth required)
		mux.HandleFunc("GET "+prefix+"/public/gate/scan", h.publicScan)
		mux.HandleFunc("POST "+prefix+"/public/gate/otp/request", h.publicRequestOTP)
		mux.HandleFunc("POST "+prefix+"/public/gate/otp/verify", h.publicVerifyOTP)
		mux.HandleFunc("POST "+prefix+"/public/gate/requests/photo", h.publicUploadVisitorPhoto)
		mux.HandleFunc("POST "+prefix+"/public/gate/requests", h.publicCreateRequest)
		mux.HandleFunc("GET "+prefix+"/public/gate/requests/{pass_id}/status", h.publicRequestStatus)
		mux.HandleFunc("POST "+prefix+"/public/gate/requests/{pass_id}/location", h.publicReportLocation)
		mux.HandleFunc("POST "+prefix+"/public/gate/redeem-code", h.publicRedeemCode)
	}
}

func (h *Handler) createSite(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateSiteRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateSite(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) updateSite(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	siteID, err := httpx.ParseUUIDParam(r, "site_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpdateSiteRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpdateSite(r.Context(), tc.TenantID, tc.UserID, siteID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listSites(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	items, err := h.svc.ListSites(r.Context(), tc.TenantID, tc.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sites": items})
}

func (h *Handler) createGate(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateGateRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateGate(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listGates(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	siteID, err := httpx.ParseUUIDParam(r, "site_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListGatesBySite(r.Context(), tc.TenantID, tc.UserID, siteID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"gates": items})
}

func (h *Handler) createDestination(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateDestinationRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateDestination(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listDestinations(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	siteID, err := httpx.ParseUUIDParam(r, "site_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListDestinationsBySite(r.Context(), tc.TenantID, tc.UserID, siteID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"destinations": items})
}

func (h *Handler) createPass(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreatePassRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreatePass(r.Context(), tc.TenantID, tc.UserID, tc.Role, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) getPass(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GetPass(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, passID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) getPassByCode(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	res, err := h.svc.GetPassByCode(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, r.PathValue("pass_code"))
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) getPublicPass(w http.ResponseWriter, r *http.Request) {
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GetPublicPass(r.Context(), passID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listPasses(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	var siteID, unitID *uuid.UUID
	if raw := r.URL.Query().Get("site_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_site_id", "site_id must be a valid UUID")
			return
		}
		siteID = &id
	}
	if raw := r.URL.Query().Get("unit_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_unit_id", "unit_id must be a valid UUID")
			return
		}
		unitID = &id
	}
	var status, entryMode *string
	if raw := r.URL.Query().Get("status"); raw != "" {
		status = &raw
	}
	if raw := r.URL.Query().Get("entry_mode"); raw != "" {
		entryMode = &raw
	}
	items, err := h.svc.ListPasses(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, siteID, status, entryMode, unitID, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"passes": items})
}

func (h *Handler) approvePass(w http.ResponseWriter, r *http.Request) {
	h.handleRoleDecision(w, r, h.svc.ApprovePass)
}

func (h *Handler) rejectPass(w http.ResponseWriter, r *http.Request) {
	h.handleRoleDecision(w, r, h.svc.RejectPass)
}

func (h *Handler) cancelPass(w http.ResponseWriter, r *http.Request) {
	h.handleDecision(w, r, h.svc.CancelPass)
}

func (h *Handler) handleRoleDecision(
	w http.ResponseWriter,
	r *http.Request,
	fn func(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID, req PassDecisionRequest) (Pass, error),
) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req PassDecisionRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.HandleError(w, err)
			return
		}
	}
	res, err := fn(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, passID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) handleDecision(
	w http.ResponseWriter,
	r *http.Request,
	fn func(ctx context.Context, tenantID, actorID, passID uuid.UUID, req PassDecisionRequest) (Pass, error),
) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req PassDecisionRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.HandleError(w, err)
			return
		}
	}
	res, err := fn(r.Context(), tc.TenantID, tc.UserID, passID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) checkIn(w http.ResponseWriter, r *http.Request) {
	h.handleScan(w, r, h.svc.CheckIn)
}

func (h *Handler) checkOut(w http.ResponseWriter, r *http.Request) {
	h.handleScan(w, r, h.svc.CheckOut)
}

func (h *Handler) handleScan(
	w http.ResponseWriter,
	r *http.Request,
	fn func(ctx context.Context, tenantID, actorID, passID uuid.UUID, req GateScanRequest) (Pass, GateEvent, error),
) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req GateScanRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.HandleError(w, err)
			return
		}
	}
	p, ev, err := fn(r.Context(), tc.TenantID, tc.UserID, passID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"pass": p, "event": ev})
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	var siteID, passID *uuid.UUID
	if raw := r.URL.Query().Get("site_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_site_id", "site_id must be a valid UUID")
			return
		}
		siteID = &id
	}
	if raw := r.URL.Query().Get("pass_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_pass_id", "pass_id must be a valid UUID")
			return
		}
		passID = &id
	}
	items, err := h.svc.ListEvents(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, siteID, passID, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": items})
}

func (h *Handler) submitExportRequest(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateDataExportRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.SubmitDataExportRequest(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listTenantExportRequests(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	items, err := h.svc.ListTenantDataExportRequests(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"requests": items})
}

func (h *Handler) adminListExportRequests(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	var status *string
	if raw := r.URL.Query().Get("status"); raw != "" {
		status = &raw
	}
	items, err := h.svc.AdminListDataExportRequests(r.Context(), p.UserID, status, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"requests": items})
}

func (h *Handler) adminDecideExportRequest(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	reqID, err := httpx.ParseUUIDParam(r, "request_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req DecideDataExportRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.AdminDecideDataExportRequest(r.Context(), p.UserID, reqID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) adminDownloadExportCSV(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFromContext(r.Context())
	reqID, err := httpx.ParseUUIDParam(r, "request_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	csvBytes, filename, err := h.svc.AdminDownloadDataExportCSV(r.Context(), p.UserID, reqID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(csvBytes)
}

func (h *Handler) publicReportLocation(w http.ResponseWriter, r *http.Request) {
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req PublicLocationPingRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.ReportPublicVisitorLocation(r.Context(), clientIPFromRequest(r), passID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func clientIPFromRequest(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func (h *Handler) getGateQRToken(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	gateID, err := httpx.ParseUUIDParam(r, "gate_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GenerateGateQRToken(r.Context(), tc.TenantID, gateID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) publicScan(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	res, err := h.svc.PublicScanGate(r.Context(), token)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) publicRequestOTP(w http.ResponseWriter, r *http.Request) {
	var req PublicOTPRequestInput
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.RequestGateOTP(r.Context(), clientIPFromRequest(r), req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) publicVerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req PublicOTPVerifyInput
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.VerifyGateOTP(r.Context(), clientIPFromRequest(r), req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) publicCreateRequest(w http.ResponseWriter, r *http.Request) {
	var req PublicGateRequestInput
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.SubmitPublicGateRequest(r.Context(), clientIPFromRequest(r), req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) publicRequestStatus(w http.ResponseWriter, r *http.Request) {
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	pollToken := r.URL.Query().Get("poll_token")
	res, err := h.svc.GetPublicRequestStatus(r.Context(), passID, pollToken)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) decidePass(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req DecidePassRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.DecidePass(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, passID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) preApprovePass(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req PreApprovePassRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreatePreApprovedPass(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) publicRedeemCode(w http.ResponseWriter, r *http.Request) {
	var req PublicRedeemCodeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	p, ev, err := h.svc.RedeemCodePublic(r.Context(), clientIPFromRequest(r), req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"pass": p, "event": ev, "message": "Entry Approved"})
}

func (h *Handler) verifyCodeGuard(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req VerifyCodeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	p, ev, err := h.svc.VerifyCodeGuard(r.Context(), tc.TenantID, tc.UserID, clientIPFromRequest(r), req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"pass": p, "event": ev})
}

func (h *Handler) createFrequentStaff(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req FrequentStaffRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	p, units, err := h.svc.CreateFrequentStaffPass(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"pass": p, "units": units})
}

func (h *Handler) setFrequentStaffUnits(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpdatePassUnitsRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	units, err := h.svc.SetFrequentStaffUnits(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, passID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"units": units})
}

func (h *Handler) listPassUnits(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	units, err := h.svc.ListPassUnits(r.Context(), tc.TenantID, passID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"units": units})
}

func (h *Handler) listMyPasses(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	var status, entryMode *string
	if raw := r.URL.Query().Get("status"); raw != "" {
		status = &raw
	}
	if raw := r.URL.Query().Get("entry_mode"); raw != "" {
		entryMode = &raw
	}
	items, err := h.svc.ListMyUnitPasses(r.Context(), tc.TenantID, tc.UserID, status, entryMode, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"passes": items})
}

func readPhotoMultipart(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 550<<10)
	if err := r.ParseMultipartForm(600 << 10); err != nil {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_multipart", "expected multipart form upload <= 500 KB")
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}
	file, _, err := r.FormFile("photo")
	if err != nil {
		return nil, httpx.NewError(http.StatusBadRequest, "missing_photo", "multipart field 'photo' is required")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, visitorPhotoMaxBytes+1))
	if err != nil {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_photo", "failed to read uploaded photo")
	}
	return data, nil
}

func (h *Handler) publicUploadVisitorPhoto(w http.ResponseWriter, r *http.Request) {
	data, err := readPhotoMultipart(w, r)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	sessionTok := strings.TrimSpace(r.FormValue("visitor_session_token"))
	if sessionTok == "" {
		sessionTok = strings.TrimSpace(r.Header.Get("X-Visitor-Session-Token"))
	}
	res, err := h.svc.UploadPublicVisitorPhoto(r.Context(), clientIPFromRequest(r), sessionTok, data)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) uploadPassPhoto(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	passID, err := httpx.ParseUUIDParam(r, "pass_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	data, err := readPhotoMultipart(w, r)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UploadGuardPassPhoto(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, passID, data)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) getSiteSummary(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	siteID, err := httpx.ParseUUIDParam(r, "site_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GetSiteSummary(r.Context(), tc.TenantID, tc.UserID, tc.Role, tc.IsSuperAdmin, siteID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) streamNotifications(w http.ResponseWriter, r *http.Request) {
	if h.svc.sseHub == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "sse_unavailable", "notification stream is not initialized")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "streaming_unsupported", "streaming is not supported")
		return
	}

	// Disable http.Server WriteTimeout for long-lived SSE stream
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	tc, _ := middleware.TenantFromContext(r.Context())
	includeDesk := tc.IsSuperAdmin || tc.Role == "owner" || tc.Role == "admin" || tc.Role == "manager" || tc.Role == "guard"

	ch, unsubscribe := h.svc.sseHub.Subscribe(tc.TenantID, tc.UserID, includeDesk)
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "event: connected\ndata: {\"tenant_id\":%q}\n\n", tc.TenantID.String())
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case evt, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(evt)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt.Type, b)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}
