package server

import (
	"context"
	"log/slog"
	"net/http"

	"projectx/backend/internal/core"
	"projectx/backend/internal/httpx"
	"projectx/backend/internal/middleware"
	"projectx/backend/internal/modules/gate"
	"projectx/backend/internal/modules/pos"
)

// Dependencies bundles the modular monolith services and infrastructure hooks.
type Dependencies struct {
	Logger         *slog.Logger
	CORSOrigins    []string
	TokenVerifier  middleware.TokenVerifier
	CoreService    *core.Service
	GateService    *gate.Service
	POSService     *pos.Service
	ReadinessCheck func(ctx context.Context) error
}

// NewRouter wires all core and vertical module HTTP routes behind shared middleware.
func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if deps.ReadinessCheck != nil {
			if err := deps.ReadinessCheck(r.Context()); err != nil {
				httpx.WriteError(w, http.StatusServiceUnavailable, "not_ready", "database readiness check failed")
				return
			}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	authMW := middleware.Auth(deps.TokenVerifier, deps.CoreService)
	tenantMW := middleware.RequireTenant(deps.CoreService)

	core.NewHandler(deps.CoreService).RegisterRoutes(mux, authMW, tenantMW)
	gate.NewHandler(deps.GateService).RegisterRoutes(mux, authMW, tenantMW, deps.CoreService)
	pos.NewHandler(deps.POSService).RegisterRoutes(mux, authMW, tenantMW, deps.CoreService, deps.CoreService)

	return middleware.Chain(
		mux,
		middleware.Recover(deps.Logger),
		middleware.RequestLogger(deps.Logger),
		middleware.CORS(deps.CORSOrigins),
	)
}
