package pos

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projectx/backend/internal/core"
	"projectx/backend/internal/httpx"
)

var (
	validOrderTypes     = map[string]bool{"dine_in": true, "takeaway": true, "delivery": true}
	validKOTStatuses    = map[string]bool{"pending": true, "preparing": true, "ready": true, "served": true, "cancelled": true}
	validPaymentMethods = map[string]bool{"cash": true, "upi": true, "card": true, "wallet": true, "bank_transfer": true, "credit_note_adjustment": true}
)

// TenantProvider supplies workspace address defaults for outlet inheritance.
type TenantProvider interface {
	GetTenant(ctx context.Context, tenantID uuid.UUID) (core.Tenant, error)
}

// Service implements Restaurant Billing / POS business rules and GST integrity.
type Service struct {
	repo    Repository
	guests  core.GuestResolver
	tenants TenantProvider
	sseHub  *core.SSEHub
	nowFn   func() time.Time
}

// NewService constructs a POS Service.
func NewService(repo Repository, guests core.GuestResolver) *Service {
	var tp TenantProvider
	if p, ok := guests.(TenantProvider); ok {
		tp = p
	}
	return &Service{
		repo:    repo,
		guests:  guests,
		tenants: tp,
		nowFn:   time.Now,
	}
}

// SetTenantProvider overrides the workspace lookup used to auto-inherit address on new outlets.
func (s *Service) SetTenantProvider(tp TenantProvider) {
	s.tenants = tp
}

// SetSSEHub wires the shared SSE hub for real-time Kitchen Display (KDS) broadcasts.
func (s *Service) SetSSEHub(hub *core.SSEHub) {
	s.sseHub = hub
}

// SetNowFunc overrides the service clock (for deterministic tests).
func (s *Service) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		s.nowFn = fn
	}
}

func shortCode(prefix string) string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(b[:]))
}

func (s *Service) CreateOutlet(ctx context.Context, tenantID, actorID uuid.UUID, req CreateOutletRequest) (Outlet, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.Name == "" || req.Code == "" {
		return Outlet{}, httpx.NewError(http.StatusBadRequest, "invalid_outlet", "name and code are required")
	}
	if (req.Address == nil || strings.TrimSpace(*req.Address) == "") && s.tenants != nil {
		if t, err := s.tenants.GetTenant(ctx, tenantID); err == nil {
			req.Address = t.FormattedAddress()
		}
	}
	if req.StateCode == "" {
		req.StateCode = "27"
	}
	if req.InvoicePrefix == "" {
		req.InvoicePrefix = "INV"
	}
	return s.repo.CreateOutlet(ctx, tenantID, actorID, req)
}

func (s *Service) ListOutlets(ctx context.Context, tenantID, actorID uuid.UUID) ([]Outlet, error) {
	return s.repo.ListOutlets(ctx, tenantID, actorID)
}

func (s *Service) CreateMenuCategory(ctx context.Context, tenantID, actorID uuid.UUID, req CreateMenuCategoryRequest) (MenuCategory, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.OutletID == uuid.Nil || req.Name == "" {
		return MenuCategory{}, httpx.NewError(http.StatusBadRequest, "invalid_category", "outlet_id and name are required")
	}
	if _, err := s.repo.GetOutlet(ctx, tenantID, req.OutletID); err != nil {
		return MenuCategory{}, err
	}
	return s.repo.CreateMenuCategory(ctx, tenantID, actorID, req)
}

func (s *Service) ListMenuCategories(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]MenuCategory, error) {
	return s.repo.ListMenuCategories(ctx, tenantID, actorID, outletID)
}

func (s *Service) CreateMenuItem(ctx context.Context, tenantID, actorID uuid.UUID, req CreateMenuItemRequest) (MenuItem, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.SKU = strings.ToUpper(strings.TrimSpace(req.SKU))
	if req.OutletID == uuid.Nil || req.Name == "" || req.SKU == "" {
		return MenuItem{}, httpx.NewError(http.StatusBadRequest, "invalid_menu_item", "outlet_id, sku, and name are required")
	}
	if req.PricePaise < 0 {
		return MenuItem{}, httpx.NewError(http.StatusBadRequest, "invalid_price", "price_paise must be non-negative")
	}
	if req.TaxRateBps < 0 || req.TaxRateBps > 10000 {
		return MenuItem{}, httpx.NewError(http.StatusBadRequest, "invalid_tax_rate", "tax_rate_bps must be between 0 and 10000")
	}
	variants, modGroups, err := validateVariantsAndModifiers(req.Variants, req.ModifierGroups)
	if err != nil {
		return MenuItem{}, err
	}
	req.Variants = variants
	req.ModifierGroups = modGroups
	if _, err := s.repo.GetOutlet(ctx, tenantID, req.OutletID); err != nil {
		return MenuItem{}, err
	}
	return s.repo.CreateMenuItem(ctx, tenantID, actorID, req)
}

func (s *Service) ListMenuItems(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]MenuItem, error) {
	return s.repo.ListMenuItems(ctx, tenantID, actorID, outletID)
}

func (s *Service) buildOrderItems(ctx context.Context, tenantID, outletID uuid.UUID, inputs []OrderItemInput, stateCode string) ([]OrderItem, int64, int64, json.RawMessage, error) {
	if len(inputs) == 0 {
		return nil, 0, 0, nil, httpx.NewError(http.StatusBadRequest, "empty_items", "at least one item is required")
	}
	ids := make([]uuid.UUID, 0, len(inputs))
	for _, in := range inputs {
		if in.MenuItemID == uuid.Nil || in.Quantity <= 0 {
			return nil, 0, 0, nil, httpx.NewError(http.StatusBadRequest, "invalid_order_item", "menu_item_id and positive quantity are required")
		}
		ids = append(ids, in.MenuItemID)
	}
	menuRows, err := s.repo.GetMenuItemsByIDs(ctx, tenantID, outletID, ids)
	if err != nil {
		return nil, 0, 0, nil, err
	}
	byID := make(map[uuid.UUID]MenuItem, len(menuRows))
	for _, m := range menuRows {
		byID[m.ItemID] = m
	}

	var subtotalSum, taxSum int64
	orderItems := make([]OrderItem, 0, len(inputs))
	kotSnapshot := make([]map[string]any, 0, len(inputs))

	for _, in := range inputs {
		m, ok := byID[in.MenuItemID]
		if !ok {
			return nil, 0, 0, nil, httpx.NewError(http.StatusBadRequest, "menu_item_not_found", "menu item does not belong to outlet", in.MenuItemID)
		}
		if !m.IsAvailable {
			return nil, 0, 0, nil, httpx.NewError(http.StatusConflict, "menu_item_unavailable", "menu item is currently unavailable: "+m.Name)
		}
		unitPricePaise, formattedName, selVariant, selMods, modLabels, err := resolveItemPricing(m, in.VariantCode, in.ModifierCodes)
		if err != nil {
			return nil, 0, 0, nil, err
		}
		calc := ComputeLineTax(unitPricePaise, in.Quantity, 0, m.TaxRateBps, stateCode, stateCode)
		subtotalSum += calc.SubtotalPaise
		taxSum += calc.TotalTaxPaise

		orderItems = append(orderItems, OrderItem{
			TenantID:          tenantID,
			MenuItemID:        m.ItemID,
			ItemName:          formattedName,
			HSNSACCode:        m.HSNSACCode,
			Quantity:          in.Quantity,
			UnitPricePaise:    unitPricePaise,
			TaxRateBps:        m.TaxRateBps,
			SubtotalPaise:     calc.SubtotalPaise,
			TaxPaise:          calc.TotalTaxPaise,
			TotalPaise:        calc.TotalPaise,
			SelectedVariant:   selVariant,
			SelectedModifiers: selMods,
			Notes:             in.Notes,
		})
		kotItem := map[string]any{
			"menu_item_id": m.ItemID,
			"item_name":    formattedName,
			"quantity":     in.Quantity,
			"notes":        in.Notes,
		}
		if selVariant != nil {
			kotItem["variant_label"] = selVariant.Label
		}
		if len(modLabels) > 0 {
			kotItem["modifiers"] = modLabels
		}
		kotSnapshot = append(kotSnapshot, kotItem)
	}
	kotJSON, _ := json.Marshal(kotSnapshot)
	return orderItems, subtotalSum, taxSum, kotJSON, nil
}

func (s *Service) CreateOrder(ctx context.Context, tenantID, actorID uuid.UUID, req CreateOrderRequest) (Order, error) {
	if req.OutletID == uuid.Nil {
		return Order{}, httpx.NewError(http.StatusBadRequest, "invalid_outlet", "outlet_id is required")
	}
	if req.OrderType == "" {
		req.OrderType = "dine_in"
	}
	if !validOrderTypes[req.OrderType] {
		return Order{}, httpx.NewError(http.StatusBadRequest, "invalid_order_type", "unsupported order_type")
	}
	if req.DiscountPaise < 0 {
		return Order{}, httpx.NewError(http.StatusBadRequest, "invalid_discount", "discount_paise must be non-negative")
	}

	outlet, err := s.repo.GetOutlet(ctx, tenantID, req.OutletID)
	if err != nil {
		return Order{}, err
	}

	tableLabel := req.TableLabel
	if req.TableID != nil && *req.TableID != uuid.Nil {
		tbl, err := s.repo.GetTable(ctx, tenantID, *req.TableID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Order{}, httpx.NewError(http.StatusNotFound, "table_not_found", "selected table was not found")
			}
			return Order{}, err
		}
		if tbl.OutletID != req.OutletID {
			return Order{}, httpx.NewError(http.StatusBadRequest, "table_outlet_mismatch", "table does not belong to outlet")
		}
		if !tbl.IsActive {
			return Order{}, httpx.NewError(http.StatusConflict, "table_inactive", "selected table is disabled")
		}
		if tableLabel == nil || strings.TrimSpace(*tableLabel) == "" {
			code := tbl.TableCode
			tableLabel = &code
		}
		if !req.AllowDuplicateTable {
			existing, exErr := s.repo.GetActiveOrderByTable(ctx, tenantID, tbl.TableID)
			if exErr == nil {
				return Order{}, httpx.NewError(http.StatusConflict, "table_already_occupied", "table already has an active open order", map[string]any{
					"active_order_id":     existing.OrderID,
					"active_order_number": existing.OrderNumber,
				})
			} else if !errors.Is(exErr, pgx.ErrNoRows) {
				return Order{}, exErr
			}
		}
	}

	var customerUserID *uuid.UUID
	customerName := req.CustomerName
	customerMobile := req.CustomerMobile
	if customerName != nil && (customerMobile != nil || req.CustomerEmail != nil) {
		guest, err := s.guests.ResolveOrCreateGuest(ctx, *customerName, customerMobile, req.CustomerEmail)
		if err != nil {
			return Order{}, err
		}
		customerUserID = &guest.UserID
		customerName = &guest.UserName
		customerMobile = guest.UserMobile
	}

	items, subtotal, tax, kotJSON, err := s.buildOrderItems(ctx, tenantID, req.OutletID, req.Items, outlet.StateCode)
	if err != nil {
		return Order{}, err
	}
	if req.DiscountPaise > subtotal {
		return Order{}, httpx.NewError(http.StatusBadRequest, "discount_exceeds_subtotal", "discount_paise cannot exceed subtotal")
	}
	total := subtotal - req.DiscountPaise + tax

	ord := Order{
		TenantID:       tenantID,
		OutletID:       req.OutletID,
		OrderNumber:    shortCode("ORD"),
		OrderType:      req.OrderType,
		TableID:        req.TableID,
		TableLabel:     tableLabel,
		CustomerUserID: customerUserID,
		CustomerName:   customerName,
		CustomerMobile: customerMobile,
		Status:         "in_kitchen",
		SubtotalPaise:  subtotal,
		DiscountPaise:  req.DiscountPaise,
		TaxPaise:       tax,
		TotalPaise:     total,
		Notes:          req.Notes,
	}
	kot := KOT{
		TenantID:  tenantID,
		OutletID:  req.OutletID,
		KOTNumber: shortCode("KOT"),
		Status:    "pending",
		Items:     kotJSON,
		Notes:     req.Notes,
	}
	created, err := s.repo.CreateOrderWithKOT(ctx, tenantID, actorID, ord, kot, items)
	if err != nil {
		return Order{}, err
	}
	if len(created.KOTs) > 0 {
		s.broadcastKOTEvent(ctx, "kot_created", created.KOTs[0])
	}
	return created, nil
}

func (s *Service) GetOrder(ctx context.Context, tenantID, orderID uuid.UUID) (Order, error) {
	return s.repo.GetOrderWithDetails(ctx, tenantID, orderID)
}

func (s *Service) ListOrders(ctx context.Context, tenantID, actorID uuid.UUID, outletID *uuid.UUID, status *string, limit, offset int32) ([]Order, error) {
	return s.repo.ListOrders(ctx, tenantID, actorID, outletID, status, limit, offset)
}

func (s *Service) AddKOT(ctx context.Context, tenantID, actorID, orderID uuid.UUID, req CreateKOTRequest) (Order, KOT, error) {
	ord, err := s.repo.GetOrderWithDetails(ctx, tenantID, orderID)
	if err != nil {
		return Order{}, KOT{}, err
	}
	if ord.Status == "billed" || ord.Status == "cancelled" {
		return Order{}, KOT{}, httpx.NewError(http.StatusConflict, "order_closed", "cannot add KOT to a billed or cancelled order")
	}
	outlet, err := s.repo.GetOutlet(ctx, tenantID, ord.OutletID)
	if err != nil {
		return Order{}, KOT{}, err
	}
	items, addSub, addTax, kotJSON, err := s.buildOrderItems(ctx, tenantID, ord.OutletID, req.Items, outlet.StateCode)
	if err != nil {
		return Order{}, KOT{}, err
	}

	ord.Status = "in_kitchen"
	ord.SubtotalPaise += addSub
	ord.TaxPaise += addTax
	ord.TotalPaise = ord.SubtotalPaise - ord.DiscountPaise + ord.TaxPaise

	kot := KOT{
		TenantID:  tenantID,
		OutletID:  ord.OutletID,
		OrderID:   ord.OrderID,
		KOTNumber: shortCode("KOT"),
		Status:    "pending",
		Items:     kotJSON,
		Notes:     req.Notes,
	}
	updatedOrd, createdKOT, err := s.repo.AddKOTToOrder(ctx, tenantID, actorID, ord, kot, items)
	if err != nil {
		return Order{}, KOT{}, err
	}
	s.broadcastKOTEvent(ctx, "kot_created", createdKOT)
	return updatedOrd, createdKOT, nil
}

func (s *Service) UpdateKOTStatus(ctx context.Context, tenantID, actorID, kotID uuid.UUID, req UpdateKOTStatusRequest) (KOT, error) {
	if !validKOTStatuses[req.Status] {
		return KOT{}, httpx.NewError(http.StatusBadRequest, "invalid_kot_status", "unsupported kot status")
	}
	updated, err := s.repo.UpdateKOTStatus(ctx, tenantID, actorID, kotID, req.Status)
	if err != nil {
		return KOT{}, err
	}
	s.broadcastKOTEvent(ctx, "kot_updated", updated)
	return updated, nil
}

// CreateInvoice finalizes an immutable GST invoice with gap-free FY sequential numbering and optional split payments.
func (s *Service) CreateInvoice(ctx context.Context, tenantID, actorID uuid.UUID, req CreateInvoiceRequest) (Invoice, error) {
	if req.OutletID == uuid.Nil {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "invalid_outlet", "outlet_id is required")
	}
	if req.DiscountPaise < 0 {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "invalid_discount", "discount_paise must be non-negative")
	}

	outlet, err := s.repo.GetOutlet(ctx, tenantID, req.OutletID)
	if err != nil {
		return Invoice{}, err
	}

	placeOfSupply := strings.TrimSpace(req.PlaceOfSupply)
	if placeOfSupply == "" {
		placeOfSupply = outlet.StateCode
	}

	type rawLine struct {
		menuItemID *uuid.UUID
		name       string
		hsn        string
		qty        int32
		unitPrice  int64
		taxRateBps int32
	}
	var lines []rawLine
	var order *Order

	if req.OrderID != nil {
		o, err := s.repo.GetOrderWithDetails(ctx, tenantID, *req.OrderID)
		if err != nil {
			return Invoice{}, err
		}
		if o.OutletID != req.OutletID {
			return Invoice{}, httpx.NewError(http.StatusBadRequest, "order_outlet_mismatch", "order does not belong to outlet")
		}
		if o.Status == "billed" {
			return Invoice{}, httpx.NewError(http.StatusConflict, "order_already_billed", "order is already billed")
		}
		if o.Status == "cancelled" {
			return Invoice{}, httpx.NewError(http.StatusConflict, "order_cancelled", "cannot bill a cancelled order")
		}
		order = &o
		for _, it := range o.Items {
			id := it.MenuItemID
			lines = append(lines, rawLine{
				menuItemID: &id,
				name:       it.ItemName,
				hsn:        it.HSNSACCode,
				qty:        it.Quantity,
				unitPrice:  it.UnitPricePaise,
				taxRateBps: it.TaxRateBps,
			})
		}
		if req.DiscountPaise == 0 && o.DiscountPaise > 0 {
			req.DiscountPaise = o.DiscountPaise
		}
		if strings.TrimSpace(req.CustomerName) == "" && o.CustomerName != nil {
			req.CustomerName = *o.CustomerName
		}
		if req.CustomerMobile == nil && o.CustomerMobile != nil {
			req.CustomerMobile = o.CustomerMobile
		}
	} else {
		items, _, _, _, err := s.buildOrderItems(ctx, tenantID, req.OutletID, req.Items, outlet.StateCode)
		if err != nil {
			return Invoice{}, err
		}
		for _, it := range items {
			id := it.MenuItemID
			lines = append(lines, rawLine{
				menuItemID: &id,
				name:       it.ItemName,
				hsn:        it.HSNSACCode,
				qty:        it.Quantity,
				unitPrice:  it.UnitPricePaise,
				taxRateBps: it.TaxRateBps,
			})
		}
	}

	if len(lines) == 0 {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "empty_invoice", "invoice must contain at least one line item")
	}

	// Historical customer snapshot & optional core.users walk-in resolution
	customerName := strings.TrimSpace(req.CustomerName)
	if customerName == "" {
		customerName = "Walk-in Customer"
	}
	var customerUserID *uuid.UUID
	customerMobile := req.CustomerMobile
	if order != nil && order.CustomerUserID != nil {
		customerUserID = order.CustomerUserID
	} else if customerMobile != nil || req.CustomerEmail != nil {
		guest, err := s.guests.ResolveOrCreateGuest(ctx, customerName, customerMobile, req.CustomerEmail)
		if err != nil {
			return Invoice{}, err
		}
		customerUserID = &guest.UserID
		customerName = guest.UserName
		customerMobile = guest.UserMobile
	}

	subtotals := make([]int64, len(lines))
	var subtotalSum int64
	for i, l := range lines {
		sub := l.unitPrice * int64(l.qty)
		subtotals[i] = sub
		subtotalSum += sub
	}
	if req.DiscountPaise > subtotalSum {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "discount_exceeds_subtotal", "discount_paise cannot exceed subtotal")
	}
	discounts := AllocateDiscounts(subtotals, req.DiscountPaise)

	invItems := make([]InvoiceItem, 0, len(lines))
	var cgstSum, sgstSum, igstSum, taxSum, grossSum int64
	for i, l := range lines {
		calc := ComputeLineTax(l.unitPrice, l.qty, discounts[i], l.taxRateBps, outlet.StateCode, placeOfSupply)
		cgstSum += calc.CGSTPaise
		sgstSum += calc.SGSTPaise
		igstSum += calc.IGSTPaise
		taxSum += calc.TotalTaxPaise
		grossSum += calc.TotalPaise

		invItems = append(invItems, InvoiceItem{
			TenantID:       tenantID,
			MenuItemID:     l.menuItemID,
			ItemName:       l.name,
			HSNSACCode:     l.hsn,
			Quantity:       l.qty,
			UnitPricePaise: l.unitPrice,
			DiscountPaise:  calc.DiscountPaise,
			TaxablePaise:   calc.TaxablePaise,
			TaxRateBps:     l.taxRateBps,
			CGSTPaise:      calc.CGSTPaise,
			SGSTPaise:      calc.SGSTPaise,
			IGSTPaise:      calc.IGSTPaise,
			TotalPaise:     calc.TotalPaise,
		})
	}

	var roundOff int64
	if req.RoundToRupee {
		roundOff = ComputeRoundOffPaise(grossSum)
	}
	finalTotal := grossSum + roundOff

	payments, err := validatePayments(req.Payments, 0, finalTotal)
	if err != nil {
		return Invoice{}, err
	}

	inv := Invoice{
		TenantID:       tenantID,
		OutletID:       req.OutletID,
		OrderID:        req.OrderID,
		DocumentType:   "tax_invoice",
		FYCode:         FinancialYearCode(s.nowFn()),
		CustomerUserID: customerUserID,
		CustomerName:   customerName,
		CustomerMobile: customerMobile,
		CustomerGSTIN:  req.CustomerGSTIN,
		SellerGSTIN:    outlet.GSTIN,
		PlaceOfSupply:  placeOfSupply,
		SubtotalPaise:  subtotalSum,
		DiscountPaise:  req.DiscountPaise,
		CGSTPaise:      cgstSum,
		SGSTPaise:      sgstSum,
		IGSTPaise:      igstSum,
		TotalTaxPaise:  taxSum,
		RoundOffPaise:  roundOff,
		TotalPaise:     finalTotal,
		IsFinalized:    true,
		Notes:          req.Notes,
	}

	return s.repo.CreateFinalizedInvoice(ctx, tenantID, actorID, outlet.InvoicePrefix, inv, invItems, payments, req.OrderID != nil)
}

// IssueCreditNote creates an immutable credit note against a finalized tax invoice (never mutating the original invoice).
func (s *Service) IssueCreditNote(ctx context.Context, tenantID, actorID, parentInvoiceID uuid.UUID, req CreateCreditNoteRequest) (Invoice, error) {
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "reason_required", "reason is required for a credit note")
	}
	parent, err := s.repo.GetInvoiceWithDetails(ctx, tenantID, parentInvoiceID)
	if err != nil {
		return Invoice{}, err
	}
	if parent.DocumentType != "tax_invoice" {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "invalid_parent_invoice", "credit notes can only be issued against a tax_invoice")
	}
	alreadyCredited, err := s.repo.SumCreditNotesForInvoice(ctx, tenantID, parentInvoiceID)
	if err != nil {
		return Invoice{}, err
	}
	remaining := parent.TotalPaise - alreadyCredited
	if remaining <= 0 {
		return Invoice{}, httpx.NewError(http.StatusConflict, "already_fully_credited", "invoice has already been fully credited")
	}

	creditAmount := req.AmountPaise
	if req.Full {
		creditAmount = remaining
	}
	if creditAmount <= 0 || creditAmount > remaining {
		return Invoice{}, httpx.NewError(http.StatusBadRequest, "invalid_credit_amount", "credit amount must be positive and not exceed remaining creditable balance")
	}

	outlet, err := s.repo.GetOutlet(ctx, tenantID, parent.OutletID)
	if err != nil {
		return Invoice{}, err
	}

	// Scale tax components proportionally in integer paise when partial, or exact negation when full.
	var sub, disc, cgst, sgst, igst, tax, roundOff int64
	if creditAmount == parent.TotalPaise {
		sub = -parent.SubtotalPaise
		disc = -parent.DiscountPaise
		cgst = -parent.CGSTPaise
		sgst = -parent.SGSTPaise
		igst = -parent.IGSTPaise
		tax = -parent.TotalTaxPaise
		roundOff = -parent.RoundOffPaise
	} else {
		// Partial credit note scales taxable & tax proportionally in integer paise, ensuring exact total balance.
		tax = -((parent.TotalTaxPaise * creditAmount) / parent.TotalPaise)
		cgst = tax / 2
		sgst = tax - cgst
		if parent.IGSTPaise > 0 {
			igst = tax
			cgst = 0
			sgst = 0
		}
		sub = -(creditAmount + tax) // note: tax is negative, so -creditAmount - tax
	}

	cnItems := []InvoiceItem{{
		TenantID:       tenantID,
		ItemName:       "Credit Note Adjustment: " + req.Reason,
		HSNSACCode:     "996331",
		Quantity:       1,
		UnitPricePaise: sub,
		DiscountPaise:  disc,
		TaxablePaise:   sub - disc,
		TaxRateBps:     0,
		CGSTPaise:      cgst,
		SGSTPaise:      sgst,
		IGSTPaise:      igst,
		TotalPaise:     -creditAmount,
	}}

	cn := Invoice{
		TenantID:        tenantID,
		OutletID:        parent.OutletID,
		OrderID:         parent.OrderID,
		DocumentType:    "credit_note",
		ParentInvoiceID: &parent.InvoiceID,
		FYCode:          FinancialYearCode(s.nowFn()),
		CustomerUserID:  parent.CustomerUserID,
		CustomerName:    parent.CustomerName,
		CustomerMobile:  parent.CustomerMobile,
		CustomerGSTIN:   parent.CustomerGSTIN,
		SellerGSTIN:     parent.SellerGSTIN,
		PlaceOfSupply:   parent.PlaceOfSupply,
		SubtotalPaise:   sub,
		DiscountPaise:   disc,
		CGSTPaise:       cgst,
		SGSTPaise:       sgst,
		IGSTPaise:       igst,
		TotalTaxPaise:   tax,
		RoundOffPaise:   roundOff,
		TotalPaise:      -creditAmount,
		IsFinalized:     true,
		Notes:           &req.Reason,
	}

	return s.repo.CreateFinalizedInvoice(ctx, tenantID, actorID, outlet.InvoicePrefix, cn, cnItems, nil, false)
}

func (s *Service) GetInvoice(ctx context.Context, tenantID, invoiceID uuid.UUID) (Invoice, error) {
	return s.repo.GetInvoiceWithDetails(ctx, tenantID, invoiceID)
}

func (s *Service) ListInvoices(ctx context.Context, tenantID, actorID uuid.UUID, outletID *uuid.UUID, docType *string, limit, offset int32) ([]Invoice, error) {
	return s.repo.ListInvoices(ctx, tenantID, actorID, outletID, docType, limit, offset)
}

func (s *Service) RecordPayments(ctx context.Context, tenantID, actorID, invoiceID uuid.UUID, req RecordPaymentsRequest) ([]Payment, error) {
	if len(req.Payments) == 0 {
		return nil, httpx.NewError(http.StatusBadRequest, "empty_payments", "at least one payment leg is required")
	}
	inv, err := s.repo.GetInvoiceWithDetails(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	if inv.DocumentType != "tax_invoice" {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_invoice_type", "payments can only be recorded against a tax_invoice")
	}
	alreadyPaid, err := s.repo.SumCapturedPaymentsForInvoice(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	payments, err := validatePayments(req.Payments, alreadyPaid, inv.TotalPaise)
	if err != nil {
		return nil, err
	}
	return s.repo.AddPayments(ctx, tenantID, actorID, invoiceID, payments)
}

func validatePayments(inputs []PaymentInput, alreadyPaid, invoiceTotal int64) ([]Payment, error) {
	var sum int64
	out := make([]Payment, 0, len(inputs))
	for _, in := range inputs {
		if !validPaymentMethods[in.PaymentMethod] {
			return nil, httpx.NewError(http.StatusBadRequest, "invalid_payment_method", "unsupported payment_method: "+in.PaymentMethod)
		}
		if in.AmountPaise <= 0 {
			return nil, httpx.NewError(http.StatusBadRequest, "invalid_payment_amount", "payment amount_paise must be positive")
		}
		sum += in.AmountPaise
		out = append(out, Payment{
			PaymentMethod:   in.PaymentMethod,
			AmountPaise:     in.AmountPaise,
			Status:          "captured",
			ReferenceNumber: in.ReferenceNumber,
			Metadata:        in.Metadata,
		})
	}
	if alreadyPaid+sum > invoiceTotal {
		return nil, httpx.NewError(http.StatusConflict, "payment_exceeds_balance", "total payments exceed invoice balance due")
	}
	return out, nil
}
