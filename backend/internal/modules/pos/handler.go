package pos

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/httpx"
	"projectx/backend/internal/middleware"
)

// Handler exposes HTTP endpoints for the Restaurant Billing / POS vertical.
type Handler struct {
	svc *Service
}

// NewHandler constructs a POS Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts POS routes behind auth, tenant, module, role, and idempotency enforcement.
func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	authMW func(http.Handler) http.Handler,
	tenantMW func(http.Handler) http.Handler,
	checker middleware.TenantAccessChecker,
	idempStore middleware.IdempotencyStore,
) {
	posMW := middleware.RequireModule("pos", checker)
	idempMW := middleware.RequireIdempotency(idempStore)

	guard := func(next http.HandlerFunc, roles ...string) http.Handler {
		return authMW(tenantMW(posMW(middleware.RequireRoles(roles...)(next))))
	}
	guardIdempotent := func(next http.HandlerFunc, roles ...string) http.Handler {
		return authMW(tenantMW(posMW(middleware.RequireRoles(roles...)(idempMW(next)))))
	}

	mux.Handle("POST /api/v1/pos/outlets", guard(h.createOutlet, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/pos/outlets", guard(h.listOutlets, "owner", "admin", "manager", "cashier", "kitchen", "viewer"))

	mux.Handle("POST /api/v1/pos/categories", guard(h.createCategory, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/pos/outlets/{outlet_id}/categories", guard(h.listCategories, "owner", "admin", "manager", "cashier", "kitchen", "viewer"))

	mux.Handle("POST /api/v1/pos/menu-items", guard(h.createMenuItem, "owner", "admin", "manager"))
	mux.Handle("PATCH /api/v1/pos/menu-items/{item_id}", guard(h.updateMenuItem, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/pos/outlets/{outlet_id}/menu-items", guard(h.listMenuItems, "owner", "admin", "manager", "cashier", "kitchen", "viewer"))

	mux.Handle("POST /api/v1/pos/tables", guard(h.createTable, "owner", "admin", "manager"))
	mux.Handle("GET /api/v1/pos/outlets/{outlet_id}/tables", guard(h.listTables, "owner", "admin", "manager", "cashier", "kitchen", "viewer"))
	mux.Handle("PATCH /api/v1/pos/tables/{table_id}", guard(h.updateTable, "owner", "admin", "manager"))
	mux.Handle("DELETE /api/v1/pos/tables/{table_id}", guard(h.deleteTable, "owner", "admin", "manager"))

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

	mux.Handle("POST /api/v1/pos/orders", guardIdempotent(h.createOrder, "owner", "admin", "manager", "cashier"))
	mux.Handle("GET /api/v1/pos/orders", guard(h.listOrders, "owner", "admin", "manager", "cashier", "kitchen", "viewer"))
	mux.Handle("GET /api/v1/pos/orders/{order_id}", guard(h.getOrder, "owner", "admin", "manager", "cashier", "kitchen", "viewer"))
	mux.Handle("POST /api/v1/pos/orders/{order_id}/kots", guardIdempotent(h.addKOT, "owner", "admin", "manager", "cashier"))
	mux.Handle("GET /api/v1/pos/outlets/{outlet_id}/kots", guard(h.listActiveKOTs, "owner", "admin", "manager", "kitchen", "cashier", "viewer"))
	mux.Handle("GET /api/v1/pos/kots/stream", sseQueryAuthAdapter(guard(h.streamKOTs, "owner", "admin", "manager", "kitchen", "cashier", "viewer")))
	mux.Handle("PATCH /api/v1/pos/kots/{kot_id}/status", guard(h.updateKOTStatus, "owner", "admin", "manager", "kitchen", "cashier"))

	mux.Handle("GET /api/v1/pos/outlets/{outlet_id}/z-report", guard(h.getZReport, "owner", "admin", "manager", "cashier", "viewer"))
	mux.Handle("GET /api/v1/pos/outlets/{outlet_id}/gstr1-export", guard(h.downloadGSTR1, "owner", "admin", "manager", "viewer"))

	mux.Handle("POST /api/v1/pos/invoices", guardIdempotent(h.createInvoice, "owner", "admin", "manager", "cashier"))
	mux.Handle("GET /api/v1/pos/invoices", guard(h.listInvoices, "owner", "admin", "manager", "cashier", "viewer"))
	mux.Handle("GET /api/v1/pos/invoices/{invoice_id}", guard(h.getInvoice, "owner", "admin", "manager", "cashier", "viewer"))
	mux.Handle("POST /api/v1/pos/invoices/{invoice_id}/credit-notes", guardIdempotent(h.issueCreditNote, "owner", "admin", "manager"))
	mux.Handle("POST /api/v1/pos/invoices/{invoice_id}/payments", guardIdempotent(h.recordPayments, "owner", "admin", "manager", "cashier"))
}

func (h *Handler) createOutlet(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateOutletRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateOutlet(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listOutlets(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	items, err := h.svc.ListOutlets(r.Context(), tc.TenantID, tc.UserID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"outlets": items})
}

func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateMenuCategoryRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateMenuCategory(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	outletID, err := httpx.ParseUUIDParam(r, "outlet_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListMenuCategories(r.Context(), tc.TenantID, tc.UserID, outletID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"categories": items})
}

func (h *Handler) createMenuItem(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateMenuItemRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateMenuItem(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listMenuItems(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	outletID, err := httpx.ParseUUIDParam(r, "outlet_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListMenuItems(r.Context(), tc.TenantID, tc.UserID, outletID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"menu_items": items})
}

func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateOrderRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateOrder(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	orderID, err := httpx.ParseUUIDParam(r, "order_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GetOrder(r.Context(), tc.TenantID, orderID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	var outletID *uuid.UUID
	if raw := r.URL.Query().Get("outlet_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_outlet_id", "outlet_id must be a valid UUID")
			return
		}
		outletID = &id
	}
	var status *string
	if raw := r.URL.Query().Get("status"); raw != "" {
		status = &raw
	}
	items, err := h.svc.ListOrders(r.Context(), tc.TenantID, tc.UserID, outletID, status, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"orders": items})
}

func (h *Handler) addKOT(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	orderID, err := httpx.ParseUUIDParam(r, "order_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req CreateKOTRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	ord, kot, err := h.svc.AddKOT(r.Context(), tc.TenantID, tc.UserID, orderID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"order": ord, "kot": kot})
}

func (h *Handler) updateKOTStatus(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	kotID, err := httpx.ParseUUIDParam(r, "kot_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpdateKOTStatusRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpdateKOTStatus(r.Context(), tc.TenantID, tc.UserID, kotID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createInvoice(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateInvoiceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateInvoice(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) getInvoice(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	invoiceID, err := httpx.ParseUUIDParam(r, "invoice_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.GetInvoice(r.Context(), tc.TenantID, invoiceID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listInvoices(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	limit, offset := httpx.ParsePagination(r, 50, 200)
	var outletID *uuid.UUID
	if raw := r.URL.Query().Get("outlet_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_outlet_id", "outlet_id must be a valid UUID")
			return
		}
		outletID = &id
	}
	var docType *string
	if raw := r.URL.Query().Get("document_type"); raw != "" {
		docType = &raw
	}
	items, err := h.svc.ListInvoices(r.Context(), tc.TenantID, tc.UserID, outletID, docType, limit, offset)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"invoices": items})
}

func (h *Handler) issueCreditNote(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	invoiceID, err := httpx.ParseUUIDParam(r, "invoice_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req CreateCreditNoteRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.IssueCreditNote(r.Context(), tc.TenantID, tc.UserID, invoiceID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) recordPayments(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	invoiceID, err := httpx.ParseUUIDParam(r, "invoice_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req RecordPaymentsRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.RecordPayments(r.Context(), tc.TenantID, tc.UserID, invoiceID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"payments": items})
}

func (h *Handler) updateMenuItem(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	itemID, err := httpx.ParseUUIDParam(r, "item_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpdateMenuItemRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpdateMenuItem(r.Context(), tc.TenantID, tc.UserID, itemID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createTable(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	var req CreateTableRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.CreateTable(r.Context(), tc.TenantID, tc.UserID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) listTables(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	outletID, err := httpx.ParseUUIDParam(r, "outlet_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListTablesWithStatus(r.Context(), tc.TenantID, tc.UserID, outletID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tables": items})
}

func (h *Handler) updateTable(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	tableID, err := httpx.ParseUUIDParam(r, "table_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	var req UpdateTableRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.UpdateTable(r.Context(), tc.TenantID, tc.UserID, tableID, req)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) deleteTable(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	tableID, err := httpx.ParseUUIDParam(r, "table_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	res, err := h.svc.SoftDisableTable(r.Context(), tc.TenantID, tc.UserID, tableID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listActiveKOTs(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	outletID, err := httpx.ParseUUIDParam(r, "outlet_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	items, err := h.svc.ListActiveKOTs(r.Context(), tc.TenantID, tc.UserID, outletID)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"kots": items})
}

func (h *Handler) streamKOTs(w http.ResponseWriter, r *http.Request) {
	if h.svc.sseHub == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "sse_unavailable", "KDS stream is not initialized")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "streaming_unsupported", "streaming is not supported")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	tc, _ := middleware.TenantFromContext(r.Context())
	ch, unsubscribe := h.svc.sseHub.Subscribe(tc.TenantID, tc.UserID, true)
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
			if evt.Type != "kot_created" && evt.Type != "kot_updated" {
				continue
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

func (h *Handler) getZReport(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	outletID, err := httpx.ParseUUIDParam(r, "outlet_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	dateStr := r.URL.Query().Get("date")
	res, err := h.svc.GetZReport(r.Context(), tc.TenantID, tc.UserID, outletID, dateStr)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) downloadGSTR1(w http.ResponseWriter, r *http.Request) {
	tc, _ := middleware.TenantFromContext(r.Context())
	outletID, err := httpx.ParseUUIDParam(r, "outlet_id")
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")
	csvBytes, filename, err := h.svc.GenerateGSTR1CSV(r.Context(), tc.TenantID, tc.UserID, outletID, fromStr, toStr)
	if err != nil {
		httpx.HandleError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(csvBytes)
}
