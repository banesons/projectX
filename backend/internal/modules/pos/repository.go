package pos

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"projectx/backend/internal/db"
	"projectx/backend/internal/db/sqlc"
)

// Repository defines persistence operations for the POS vertical.
type Repository interface {
	CreateOutlet(ctx context.Context, tenantID, actorID uuid.UUID, req CreateOutletRequest) (Outlet, error)
	GetOutlet(ctx context.Context, tenantID, outletID uuid.UUID) (Outlet, error)
	ListOutlets(ctx context.Context, tenantID, actorID uuid.UUID) ([]Outlet, error)

	CreateMenuCategory(ctx context.Context, tenantID, actorID uuid.UUID, req CreateMenuCategoryRequest) (MenuCategory, error)
	ListMenuCategories(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]MenuCategory, error)

	CreateMenuItem(ctx context.Context, tenantID, actorID uuid.UUID, req CreateMenuItemRequest) (MenuItem, error)
	GetMenuItem(ctx context.Context, tenantID, itemID uuid.UUID) (MenuItem, error)
	UpdateMenuItem(ctx context.Context, tenantID, actorID, itemID uuid.UUID, req UpdateMenuItemRequest) (MenuItem, error)
	ListMenuItems(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]MenuItem, error)
	GetMenuItemsByIDs(ctx context.Context, tenantID, outletID uuid.UUID, ids []uuid.UUID) ([]MenuItem, error)

	CreateTable(ctx context.Context, tenantID, actorID uuid.UUID, req CreateTableRequest) (Table, error)
	GetTable(ctx context.Context, tenantID, tableID uuid.UUID) (Table, error)
	UpdateTable(ctx context.Context, tenantID, actorID, tableID uuid.UUID, req UpdateTableRequest) (Table, error)
	SoftDisableTable(ctx context.Context, tenantID, actorID, tableID uuid.UUID) (Table, error)
	ListTablesWithActiveOrders(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]Table, error)

	CreateOrderWithKOT(ctx context.Context, tenantID, actorID uuid.UUID, ord Order, kot KOT, items []OrderItem) (Order, error)
	GetOrderWithDetails(ctx context.Context, tenantID, orderID uuid.UUID) (Order, error)
	GetActiveOrderByTable(ctx context.Context, tenantID, tableID uuid.UUID) (Order, error)
	ListOrders(ctx context.Context, tenantID, actorID uuid.UUID, outletID *uuid.UUID, status *string, limit, offset int32) ([]Order, error)
	AddKOTToOrder(ctx context.Context, tenantID, actorID uuid.UUID, ord Order, kot KOT, newItems []OrderItem) (Order, KOT, error)
	ListActiveKOTsByOutlet(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]KOT, error)
	UpdateKOTStatus(ctx context.Context, tenantID, actorID, kotID uuid.UUID, status string) (KOT, error)

	CreateFinalizedInvoice(ctx context.Context, tenantID, actorID uuid.UUID, prefix string, inv Invoice, items []InvoiceItem, payments []Payment, markOrderBilled bool) (Invoice, error)
	GetInvoiceWithDetails(ctx context.Context, tenantID, invoiceID uuid.UUID) (Invoice, error)
	ListInvoices(ctx context.Context, tenantID, actorID uuid.UUID, outletID *uuid.UUID, docType *string, limit, offset int32) ([]Invoice, error)
	ListInvoicesByOutletRange(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]Invoice, error)
	ListInvoiceItemsByOutletRange(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]InvoiceItemWithDocType, error)
	ListPaymentsByOutletRange(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]Payment, error)
	SumCreditNotesForInvoice(ctx context.Context, tenantID, parentInvoiceID uuid.UUID) (int64, error)
	SumCapturedPaymentsForInvoice(ctx context.Context, tenantID, invoiceID uuid.UUID) (int64, error)
	AddPayments(ctx context.Context, tenantID, actorID, invoiceID uuid.UUID, payments []Payment) ([]Payment, error)
}

// PostgresRepository implements Repository using pgx + sqlc.
type PostgresRepository struct {
	store *db.Store
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(store *db.Store) *PostgresRepository {
	return &PostgresRepository{store: store}
}

func mapOutlet(o sqlc.PosOutlet) Outlet {
	return Outlet{
		OutletID:      o.OutletID,
		TenantID:      o.TenantID,
		Name:          o.Name,
		Code:          o.Code,
		GSTIN:         db.PtrFromText(o.Gstin),
		StateCode:     o.StateCode,
		Address:       db.PtrFromText(o.Address),
		Phone:         db.PtrFromText(o.Phone),
		InvoicePrefix: o.InvoicePrefix,
		IsActive:      o.IsActive,
		Settings:      db.JSONBytes(o.Settings),
		CreatedAt:     o.CreatedAt,
		UpdatedAt:     o.UpdatedAt,
	}
}

func mapCategory(c sqlc.PosMenuCategory) MenuCategory {
	return MenuCategory{
		CategoryID: c.CategoryID,
		TenantID:   c.TenantID,
		OutletID:   c.OutletID,
		Name:       c.Name,
		SortOrder:  c.SortOrder,
		IsActive:   c.IsActive,
		CreatedAt:  c.CreatedAt,
		UpdatedAt:  c.UpdatedAt,
	}
}

func decodeVariants(raw json.RawMessage) []MenuItemVariant {
	if len(raw) == 0 {
		return []MenuItemVariant{}
	}
	var out []MenuItemVariant
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []MenuItemVariant{}
	}
	return out
}

func decodeModifierGroups(raw json.RawMessage) []ModifierGroup {
	if len(raw) == 0 {
		return []ModifierGroup{}
	}
	var out []ModifierGroup
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []ModifierGroup{}
	}
	for i := range out {
		if out[i].Options == nil {
			out[i].Options = []ModifierOption{}
		}
	}
	return out
}

func decodeSelectedVariant(raw []byte) *MenuItemVariant {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var v MenuItemVariant
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return &v
}

func decodeSelectedModifiers(raw json.RawMessage) []ModifierOption {
	if len(raw) == 0 {
		return []ModifierOption{}
	}
	var out []ModifierOption
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []ModifierOption{}
	}
	return out
}

func mapMenuItemFields(
	itemID, tenantID, outletID uuid.UUID,
	categoryID *uuid.UUID,
	sku, name string,
	description pgtype.Text,
	pricePaise int64,
	taxRateBps int32,
	hsnSacCode string,
	isVeg, isAvailable bool,
	variants, modifierGroups, metadata json.RawMessage,
	createdAt, updatedAt time.Time,
) MenuItem {
	return MenuItem{
		ItemID:         itemID,
		TenantID:       tenantID,
		OutletID:       outletID,
		CategoryID:     categoryID,
		SKU:            sku,
		Name:           name,
		Description:    db.PtrFromText(description),
		PricePaise:     pricePaise,
		TaxRateBps:     taxRateBps,
		HSNSACCode:     hsnSacCode,
		IsVeg:          isVeg,
		IsAvailable:    isAvailable,
		Variants:       decodeVariants(variants),
		ModifierGroups: decodeModifierGroups(modifierGroups),
		Metadata:       db.JSONBytes(metadata),
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}
}

func mapOrderFields(
	orderID, tenantID, outletID uuid.UUID,
	orderNumber, orderType string,
	tableID *uuid.UUID,
	tableLabel pgtype.Text,
	customerUserID *uuid.UUID,
	customerName, customerMobile pgtype.Text,
	status string,
	subtotalPaise, discountPaise, taxPaise, totalPaise int64,
	notes pgtype.Text,
	createdBy *uuid.UUID,
	createdAt, updatedAt time.Time,
) Order {
	return Order{
		OrderID:        orderID,
		TenantID:       tenantID,
		OutletID:       outletID,
		OrderNumber:    orderNumber,
		OrderType:      orderType,
		TableID:        tableID,
		TableLabel:     db.PtrFromText(tableLabel),
		CustomerUserID: customerUserID,
		CustomerName:   db.PtrFromText(customerName),
		CustomerMobile: db.PtrFromText(customerMobile),
		Status:         status,
		SubtotalPaise:  subtotalPaise,
		DiscountPaise:  discountPaise,
		TaxPaise:       taxPaise,
		TotalPaise:     totalPaise,
		Notes:          db.PtrFromText(notes),
		CreatedBy:      createdBy,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}
}

func mapOrderItemFields(
	orderItemID, tenantID, orderID uuid.UUID,
	kotID *uuid.UUID,
	menuItemID uuid.UUID,
	itemName, hsnSacCode string,
	quantity int32,
	unitPricePaise int64,
	taxRateBps int32,
	subtotalPaise, taxPaise, totalPaise int64,
	selectedVariant []byte,
	selectedModifiers json.RawMessage,
	notes pgtype.Text,
	createdAt time.Time,
) OrderItem {
	return OrderItem{
		OrderItemID:       orderItemID,
		TenantID:          tenantID,
		OrderID:           orderID,
		KOTID:             kotID,
		MenuItemID:        menuItemID,
		ItemName:          itemName,
		HSNSACCode:        hsnSacCode,
		Quantity:          quantity,
		UnitPricePaise:    unitPricePaise,
		TaxRateBps:        taxRateBps,
		SubtotalPaise:     subtotalPaise,
		TaxPaise:          taxPaise,
		TotalPaise:        totalPaise,
		SelectedVariant:   decodeSelectedVariant(selectedVariant),
		SelectedModifiers: decodeSelectedModifiers(selectedModifiers),
		Notes:             db.PtrFromText(notes),
		CreatedAt:         createdAt,
	}
}

func mapTableRecord(t sqlc.PosTable) Table {
	return Table{
		TableID:         t.TableID,
		TenantID:        t.TenantID,
		OutletID:        t.OutletID,
		FloorSection:    t.FloorSection,
		TableCode:       t.TableCode,
		Capacity:        t.Capacity,
		SortOrder:       t.SortOrder,
		IsActive:        t.IsActive,
		OccupancyStatus: "free",
		CreatedAt:       t.CreatedAt,
		UpdatedAt:       t.UpdatedAt,
	}
}

func mapKOT(k sqlc.PosKot) KOT {
	return KOT{
		KOTID:     k.KotID,
		TenantID:  k.TenantID,
		OutletID:  k.OutletID,
		OrderID:   k.OrderID,
		KOTNumber: k.KotNumber,
		Status:    k.Status,
		Items:     db.JSONBytes(k.Items),
		Notes:     db.PtrFromText(k.Notes),
		CreatedBy: k.CreatedBy,
		CreatedAt: k.CreatedAt,
		UpdatedAt: k.UpdatedAt,
	}
}

func mapInvoice(inv sqlc.PosInvoice) Invoice {
	return Invoice{
		InvoiceID:       inv.InvoiceID,
		TenantID:        inv.TenantID,
		OutletID:        inv.OutletID,
		OrderID:         inv.OrderID,
		DocumentType:    inv.DocumentType,
		ParentInvoiceID: inv.ParentInvoiceID,
		FYCode:          inv.FyCode,
		SequenceNumber:  inv.SequenceNumber,
		InvoiceNumber:   inv.InvoiceNumber,
		CustomerUserID:  inv.CustomerUserID,
		CustomerName:    inv.CustomerName,
		CustomerMobile:  db.PtrFromText(inv.CustomerMobile),
		CustomerGSTIN:   db.PtrFromText(inv.CustomerGstin),
		SellerGSTIN:     db.PtrFromText(inv.SellerGstin),
		PlaceOfSupply:   inv.PlaceOfSupply,
		SubtotalPaise:   inv.SubtotalPaise,
		DiscountPaise:   inv.DiscountPaise,
		CGSTPaise:       inv.CgstPaise,
		SGSTPaise:       inv.SgstPaise,
		IGSTPaise:       inv.IgstPaise,
		TotalTaxPaise:   inv.TotalTaxPaise,
		RoundOffPaise:   inv.RoundOffPaise,
		TotalPaise:      inv.TotalPaise,
		IsFinalized:     inv.IsFinalized,
		IssuedBy:        inv.IssuedBy,
		IssuedAt:        inv.IssuedAt,
		Notes:           db.PtrFromText(inv.Notes),
		Metadata:        db.JSONBytes(inv.Metadata),
		CreatedAt:       inv.CreatedAt,
	}
}

func mapInvoiceItem(ii sqlc.PosInvoiceItem) InvoiceItem {
	return InvoiceItem{
		InvoiceItemID:  ii.InvoiceItemID,
		TenantID:       ii.TenantID,
		InvoiceID:      ii.InvoiceID,
		MenuItemID:     ii.MenuItemID,
		ItemName:       ii.ItemName,
		HSNSACCode:     ii.HsnSacCode,
		Quantity:       ii.Quantity,
		UnitPricePaise: ii.UnitPricePaise,
		DiscountPaise:  ii.DiscountPaise,
		TaxablePaise:   ii.TaxablePaise,
		TaxRateBps:     ii.TaxRateBps,
		CGSTPaise:      ii.CgstPaise,
		SGSTPaise:      ii.SgstPaise,
		IGSTPaise:      ii.IgstPaise,
		TotalPaise:     ii.TotalPaise,
		CreatedAt:      ii.CreatedAt,
	}
}

func mapPayment(p sqlc.PosPayment) Payment {
	return Payment{
		PaymentID:       p.PaymentID,
		TenantID:        p.TenantID,
		InvoiceID:       p.InvoiceID,
		PaymentMethod:   p.PaymentMethod,
		AmountPaise:     p.AmountPaise,
		Status:          p.Status,
		ReferenceNumber: db.PtrFromText(p.ReferenceNumber),
		CollectedBy:     p.CollectedBy,
		PaidAt:          p.PaidAt,
		Metadata:        db.JSONBytes(p.Metadata),
		CreatedAt:       p.CreatedAt,
	}
}

func (r *PostgresRepository) CreateOutlet(ctx context.Context, tenantID, actorID uuid.UUID, req CreateOutletRequest) (Outlet, error) {
	var out Outlet
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		o, err := q.CreateOutlet(ctx, sqlc.CreateOutletParams{
			TenantID: tenantID,
			Name:     req.Name,
			Code:     req.Code,
			Gstin:    db.TextPtr(req.GSTIN),
			Column5:  req.StateCode,
			Address:  db.TextPtr(req.Address),
			Phone:    db.TextPtr(req.Phone),
			Column8:  req.InvoicePrefix,
			Column9:  db.JSONBytes(req.Settings),
		})
		if err != nil {
			return err
		}
		out = mapOutlet(o)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetOutlet(ctx context.Context, tenantID, outletID uuid.UUID) (Outlet, error) {
	o, err := r.store.Queries.GetOutlet(ctx, sqlc.GetOutletParams{TenantID: tenantID, OutletID: outletID})
	if err != nil {
		return Outlet{}, err
	}
	return mapOutlet(o), nil
}

func (r *PostgresRepository) ListOutlets(ctx context.Context, tenantID, actorID uuid.UUID) ([]Outlet, error) {
	var out []Outlet
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListOutlets(ctx, tenantID)
		if err != nil {
			return err
		}
		out = make([]Outlet, 0, len(rows))
		for _, o := range rows {
			out = append(out, mapOutlet(o))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateMenuCategory(ctx context.Context, tenantID, actorID uuid.UUID, req CreateMenuCategoryRequest) (MenuCategory, error) {
	var out MenuCategory
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		c, err := q.CreateMenuCategory(ctx, sqlc.CreateMenuCategoryParams{
			TenantID:  tenantID,
			OutletID:  req.OutletID,
			Name:      req.Name,
			SortOrder: req.SortOrder,
		})
		if err != nil {
			return err
		}
		out = mapCategory(c)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListMenuCategories(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]MenuCategory, error) {
	var out []MenuCategory
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListMenuCategories(ctx, sqlc.ListMenuCategoriesParams{TenantID: tenantID, OutletID: outletID})
		if err != nil {
			return err
		}
		out = make([]MenuCategory, 0, len(rows))
		for _, c := range rows {
			out = append(out, mapCategory(c))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateMenuItem(ctx context.Context, tenantID, actorID uuid.UUID, req CreateMenuItemRequest) (MenuItem, error) {
	isVeg := true
	if req.IsVeg != nil {
		isVeg = *req.IsVeg
	}
	isAvail := true
	if req.IsAvailable != nil {
		isAvail = *req.IsAvailable
	}
	variantsJSON, _ := json.Marshal(req.Variants)
	if len(req.Variants) == 0 {
		variantsJSON = []byte("[]")
	}
	modGroupsJSON, _ := json.Marshal(req.ModifierGroups)
	if len(req.ModifierGroups) == 0 {
		modGroupsJSON = []byte("[]")
	}
	var out MenuItem
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		m, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
			TenantID:    tenantID,
			OutletID:    req.OutletID,
			CategoryID:  req.CategoryID,
			Sku:         req.SKU,
			Name:        req.Name,
			Description: db.TextPtr(req.Description),
			PricePaise:  req.PricePaise,
			TaxRateBps:  req.TaxRateBps,
			Column9:     req.HSNSACCode,
			IsVeg:       isVeg,
			IsAvailable: isAvail,
			Column12:    variantsJSON,
			Column13:    modGroupsJSON,
			Column14:    db.JSONBytes(req.Metadata),
		})
		if err != nil {
			return err
		}
		out = mapMenuItemFields(
			m.ItemID, m.TenantID, m.OutletID, m.CategoryID, m.Sku, m.Name, m.Description,
			m.PricePaise, m.TaxRateBps, m.HsnSacCode, m.IsVeg, m.IsAvailable,
			m.Variants, m.ModifierGroups, m.Metadata, m.CreatedAt, m.UpdatedAt,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetMenuItem(ctx context.Context, tenantID, itemID uuid.UUID) (MenuItem, error) {
	m, err := r.store.Queries.GetMenuItem(ctx, sqlc.GetMenuItemParams{TenantID: tenantID, ItemID: itemID})
	if err != nil {
		return MenuItem{}, err
	}
	return mapMenuItemFields(
		m.ItemID, m.TenantID, m.OutletID, m.CategoryID, m.Sku, m.Name, m.Description,
		m.PricePaise, m.TaxRateBps, m.HsnSacCode, m.IsVeg, m.IsAvailable,
		m.Variants, m.ModifierGroups, m.Metadata, m.CreatedAt, m.UpdatedAt,
	), nil
}

func (r *PostgresRepository) UpdateMenuItem(ctx context.Context, tenantID, actorID, itemID uuid.UUID, req UpdateMenuItemRequest) (MenuItem, error) {
	var out MenuItem
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		params := sqlc.UpdateMenuItemParams{
			TenantID:    tenantID,
			ItemID:      itemID,
			CategoryID:  req.CategoryID,
			Name:        db.TextPtr(req.Name),
			Description: db.TextPtr(req.Description),
			HsnSacCode:  db.TextPtr(req.HSNSACCode),
		}
		if req.PricePaise != nil {
			params.PricePaise = pgtype.Int8{Int64: *req.PricePaise, Valid: true}
		}
		if req.TaxRateBps != nil {
			params.TaxRateBps = pgtype.Int4{Int32: *req.TaxRateBps, Valid: true}
		}
		if req.IsVeg != nil {
			params.IsVeg = pgtype.Bool{Bool: *req.IsVeg, Valid: true}
		}
		if req.IsAvailable != nil {
			params.IsAvailable = pgtype.Bool{Bool: *req.IsAvailable, Valid: true}
		}
		if req.Variants != nil {
			b, _ := json.Marshal(*req.Variants)
			params.Variants = b
		}
		if req.ModifierGroups != nil {
			b, _ := json.Marshal(*req.ModifierGroups)
			params.ModifierGroups = b
		}
		if len(req.Metadata) > 0 {
			params.Metadata = req.Metadata
		}
		m, err := q.UpdateMenuItem(ctx, params)
		if err != nil {
			return err
		}
		out = mapMenuItemFields(
			m.ItemID, m.TenantID, m.OutletID, m.CategoryID, m.Sku, m.Name, m.Description,
			m.PricePaise, m.TaxRateBps, m.HsnSacCode, m.IsVeg, m.IsAvailable,
			m.Variants, m.ModifierGroups, m.Metadata, m.CreatedAt, m.UpdatedAt,
		)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListMenuItems(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]MenuItem, error) {
	var out []MenuItem
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListMenuItems(ctx, sqlc.ListMenuItemsParams{TenantID: tenantID, OutletID: outletID})
		if err != nil {
			return err
		}
		out = make([]MenuItem, 0, len(rows))
		for _, m := range rows {
			out = append(out, mapMenuItemFields(
				m.ItemID, m.TenantID, m.OutletID, m.CategoryID, m.Sku, m.Name, m.Description,
				m.PricePaise, m.TaxRateBps, m.HsnSacCode, m.IsVeg, m.IsAvailable,
				m.Variants, m.ModifierGroups, m.Metadata, m.CreatedAt, m.UpdatedAt,
			))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetMenuItemsByIDs(ctx context.Context, tenantID, outletID uuid.UUID, ids []uuid.UUID) ([]MenuItem, error) {
	rows, err := r.store.Queries.GetMenuItemsByIDs(ctx, sqlc.GetMenuItemsByIDsParams{
		TenantID: tenantID,
		OutletID: outletID,
		ItemIds:  ids,
	})
	if err != nil {
		return nil, err
	}
	out := make([]MenuItem, 0, len(rows))
	for _, m := range rows {
		out = append(out, mapMenuItemFields(
			m.ItemID, m.TenantID, m.OutletID, m.CategoryID, m.Sku, m.Name, m.Description,
			m.PricePaise, m.TaxRateBps, m.HsnSacCode, m.IsVeg, m.IsAvailable,
			m.Variants, m.ModifierGroups, m.Metadata, m.CreatedAt, m.UpdatedAt,
		))
	}
	return out, nil
}

func (r *PostgresRepository) CreateTable(ctx context.Context, tenantID, actorID uuid.UUID, req CreateTableRequest) (Table, error) {
	var out Table
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		t, err := q.CreateTable(ctx, sqlc.CreateTableParams{
			TenantID:  tenantID,
			OutletID:  req.OutletID,
			Column3:   req.FloorSection,
			TableCode: req.TableCode,
			Capacity:  req.Capacity,
			SortOrder: req.SortOrder,
		})
		if err != nil {
			return err
		}
		out = mapTableRecord(t)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetTable(ctx context.Context, tenantID, tableID uuid.UUID) (Table, error) {
	t, err := r.store.Queries.GetTable(ctx, sqlc.GetTableParams{TenantID: tenantID, TableID: tableID})
	if err != nil {
		return Table{}, err
	}
	return mapTableRecord(t), nil
}

func (r *PostgresRepository) UpdateTable(ctx context.Context, tenantID, actorID, tableID uuid.UUID, req UpdateTableRequest) (Table, error) {
	var out Table
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		params := sqlc.UpdateTableParams{
			TenantID:     tenantID,
			TableID:      tableID,
			FloorSection: db.TextPtr(req.FloorSection),
			TableCode:    db.TextPtr(req.TableCode),
		}
		if req.Capacity != nil {
			params.Capacity = pgtype.Int4{Int32: *req.Capacity, Valid: true}
		}
		if req.SortOrder != nil {
			params.SortOrder = pgtype.Int4{Int32: *req.SortOrder, Valid: true}
		}
		if req.IsActive != nil {
			params.IsActive = pgtype.Bool{Bool: *req.IsActive, Valid: true}
		}
		t, err := q.UpdateTable(ctx, params)
		if err != nil {
			return err
		}
		out = mapTableRecord(t)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) SoftDisableTable(ctx context.Context, tenantID, actorID, tableID uuid.UUID) (Table, error) {
	var out Table
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		t, err := q.SoftDisableTable(ctx, sqlc.SoftDisableTableParams{
			TenantID: tenantID,
			TableID:  tableID,
		})
		if err != nil {
			return err
		}
		out = mapTableRecord(t)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListTablesWithActiveOrders(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]Table, error) {
	var out []Table
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListTablesWithActiveOrders(ctx, sqlc.ListTablesWithActiveOrdersParams{
			TenantID: tenantID,
			OutletID: outletID,
		})
		if err != nil {
			return err
		}
		out = make([]Table, 0, len(rows))
		for _, r := range rows {
			tbl := Table{
				TableID:           r.TableID,
				TenantID:          r.TenantID,
				OutletID:          r.OutletID,
				FloorSection:      r.FloorSection,
				TableCode:         r.TableCode,
				Capacity:          r.Capacity,
				SortOrder:         r.SortOrder,
				IsActive:          r.IsActive,
				OccupancyStatus:   "free",
				RunningTotalPaise: r.RunningTotalPaise,
				CreatedAt:         r.CreatedAt,
				UpdatedAt:         r.UpdatedAt,
			}
			if r.HasActiveOrder {
				if parsed, parseErr := uuid.Parse(r.ActiveOrderID); parseErr == nil {
					tbl.ActiveOrderID = &parsed
				}
				if r.ActiveOrderNumber != "" {
					num := r.ActiveOrderNumber
					tbl.ActiveOrderNumber = &num
				}
				occ := r.OccupiedSince
				tbl.OccupiedSince = &occ
				if r.ActiveOrderStatus == "ready" {
					tbl.OccupancyStatus = "ready"
				} else {
					tbl.OccupancyStatus = "occupied"
				}
			}
			out = append(out, tbl)
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateOrderWithKOT(ctx context.Context, tenantID, actorID uuid.UUID, ord Order, kot KOT, items []OrderItem) (Order, error) {
	var out Order
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		createdOrd, err := q.CreateOrder(ctx, sqlc.CreateOrderParams{
			TenantID:       tenantID,
			OutletID:       ord.OutletID,
			OrderNumber:    ord.OrderNumber,
			OrderType:      ord.OrderType,
			TableID:        ord.TableID,
			TableLabel:     db.TextPtr(ord.TableLabel),
			CustomerUserID: ord.CustomerUserID,
			CustomerName:   db.TextPtr(ord.CustomerName),
			CustomerMobile: db.TextPtr(ord.CustomerMobile),
			Status:         ord.Status,
			SubtotalPaise:  ord.SubtotalPaise,
			DiscountPaise:  ord.DiscountPaise,
			TaxPaise:       ord.TaxPaise,
			TotalPaise:     ord.TotalPaise,
			Notes:          db.TextPtr(ord.Notes),
			CreatedBy:      &actorID,
		})
		if err != nil {
			return err
		}

		createdKOT, err := q.CreateKOT(ctx, sqlc.CreateKOTParams{
			TenantID:  tenantID,
			OutletID:  ord.OutletID,
			OrderID:   createdOrd.OrderID,
			KotNumber: kot.KOTNumber,
			Status:    kot.Status,
			Items:     db.JSONBytes(kot.Items),
			Notes:     db.TextPtr(kot.Notes),
			CreatedBy: &actorID,
		})
		if err != nil {
			return err
		}

		savedItems := make([]OrderItem, 0, len(items))
		for _, it := range items {
			var varBytes []byte
			if it.SelectedVariant != nil {
				varBytes, _ = json.Marshal(it.SelectedVariant)
			}
			modBytes, _ := json.Marshal(it.SelectedModifiers)
			if len(it.SelectedModifiers) == 0 {
				modBytes = []byte("[]")
			}
			row, err := q.CreateOrderItem(ctx, sqlc.CreateOrderItemParams{
				TenantID:        tenantID,
				OrderID:         createdOrd.OrderID,
				KotID:           &createdKOT.KotID,
				MenuItemID:      it.MenuItemID,
				ItemName:        it.ItemName,
				HsnSacCode:      it.HSNSACCode,
				Quantity:        it.Quantity,
				UnitPricePaise:  it.UnitPricePaise,
				TaxRateBps:      it.TaxRateBps,
				SubtotalPaise:   it.SubtotalPaise,
				TaxPaise:        it.TaxPaise,
				TotalPaise:      it.TotalPaise,
				SelectedVariant: varBytes,
				Column14:        modBytes,
				Notes:           db.TextPtr(it.Notes),
			})
			if err != nil {
				return err
			}
			savedItems = append(savedItems, mapOrderItemFields(
				row.OrderItemID, row.TenantID, row.OrderID, row.KotID, row.MenuItemID, row.ItemName, row.HsnSacCode,
				row.Quantity, row.UnitPricePaise, row.TaxRateBps, row.SubtotalPaise, row.TaxPaise, row.TotalPaise,
				row.SelectedVariant, row.SelectedModifiers, row.Notes, row.CreatedAt,
			))
		}

		out = mapOrderFields(
			createdOrd.OrderID, createdOrd.TenantID, createdOrd.OutletID, createdOrd.OrderNumber, createdOrd.OrderType,
			createdOrd.TableID, createdOrd.TableLabel, createdOrd.CustomerUserID, createdOrd.CustomerName, createdOrd.CustomerMobile,
			createdOrd.Status, createdOrd.SubtotalPaise, createdOrd.DiscountPaise, createdOrd.TaxPaise, createdOrd.TotalPaise,
			createdOrd.Notes, createdOrd.CreatedBy, createdOrd.CreatedAt, createdOrd.UpdatedAt,
		)
		out.Items = savedItems
		mappedKOT := mapKOT(createdKOT)
		mappedKOT.OrderNumber = out.OrderNumber
		mappedKOT.OrderType = out.OrderType
		mappedKOT.TableLabel = out.TableLabel
		mappedKOT.TableID = out.TableID
		out.KOTs = []KOT{mappedKOT}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetOrderWithDetails(ctx context.Context, tenantID, orderID uuid.UUID) (Order, error) {
	o, err := r.store.Queries.GetOrder(ctx, sqlc.GetOrderParams{TenantID: tenantID, OrderID: orderID})
	if err != nil {
		return Order{}, err
	}
	itemsRows, err := r.store.Queries.ListOrderItems(ctx, sqlc.ListOrderItemsParams{TenantID: tenantID, OrderID: orderID})
	if err != nil {
		return Order{}, err
	}
	kotRows, err := r.store.Queries.ListKOTsByOrder(ctx, sqlc.ListKOTsByOrderParams{TenantID: tenantID, OrderID: orderID})
	if err != nil {
		return Order{}, err
	}
	out := mapOrderFields(
		o.OrderID, o.TenantID, o.OutletID, o.OrderNumber, o.OrderType,
		o.TableID, o.TableLabel, o.CustomerUserID, o.CustomerName, o.CustomerMobile,
		o.Status, o.SubtotalPaise, o.DiscountPaise, o.TaxPaise, o.TotalPaise,
		o.Notes, o.CreatedBy, o.CreatedAt, o.UpdatedAt,
	)
	out.Items = make([]OrderItem, 0, len(itemsRows))
	for _, it := range itemsRows {
		out.Items = append(out.Items, mapOrderItemFields(
			it.OrderItemID, it.TenantID, it.OrderID, it.KotID, it.MenuItemID, it.ItemName, it.HsnSacCode,
			it.Quantity, it.UnitPricePaise, it.TaxRateBps, it.SubtotalPaise, it.TaxPaise, it.TotalPaise,
			it.SelectedVariant, it.SelectedModifiers, it.Notes, it.CreatedAt,
		))
	}
	out.KOTs = make([]KOT, 0, len(kotRows))
	for _, k := range kotRows {
		mk := mapKOT(k)
		mk.OrderNumber = out.OrderNumber
		mk.OrderType = out.OrderType
		mk.TableLabel = out.TableLabel
		mk.TableID = out.TableID
		out.KOTs = append(out.KOTs, mk)
	}
	return out, nil
}

func (r *PostgresRepository) GetActiveOrderByTable(ctx context.Context, tenantID, tableID uuid.UUID) (Order, error) {
	o, err := r.store.Queries.GetActiveOrderByTable(ctx, sqlc.GetActiveOrderByTableParams{
		TenantID: tenantID,
		TableID:  &tableID,
	})
	if err != nil {
		return Order{}, err
	}
	return mapOrderFields(
		o.OrderID, o.TenantID, o.OutletID, o.OrderNumber, o.OrderType,
		o.TableID, o.TableLabel, o.CustomerUserID, o.CustomerName, o.CustomerMobile,
		o.Status, o.SubtotalPaise, o.DiscountPaise, o.TaxPaise, o.TotalPaise,
		o.Notes, o.CreatedBy, o.CreatedAt, o.UpdatedAt,
	), nil
}

func (r *PostgresRepository) ListOrders(ctx context.Context, tenantID, actorID uuid.UUID, outletID *uuid.UUID, status *string, limit, offset int32) ([]Order, error) {
	var out []Order
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListOrders(ctx, sqlc.ListOrdersParams{
			TenantID: tenantID,
			Limit:    limit,
			Offset:   offset,
			OutletID: outletID,
			Status:   db.TextPtr(status),
		})
		if err != nil {
			return err
		}
		out = make([]Order, 0, len(rows))
		for _, o := range rows {
			out = append(out, mapOrderFields(
				o.OrderID, o.TenantID, o.OutletID, o.OrderNumber, o.OrderType,
				o.TableID, o.TableLabel, o.CustomerUserID, o.CustomerName, o.CustomerMobile,
				o.Status, o.SubtotalPaise, o.DiscountPaise, o.TaxPaise, o.TotalPaise,
				o.Notes, o.CreatedBy, o.CreatedAt, o.UpdatedAt,
			))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) AddKOTToOrder(ctx context.Context, tenantID, actorID uuid.UUID, ord Order, kot KOT, newItems []OrderItem) (Order, KOT, error) {
	var outOrder Order
	var outKOT KOT
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		createdKOT, err := q.CreateKOT(ctx, sqlc.CreateKOTParams{
			TenantID:  tenantID,
			OutletID:  ord.OutletID,
			OrderID:   ord.OrderID,
			KotNumber: kot.KOTNumber,
			Status:    kot.Status,
			Items:     db.JSONBytes(kot.Items),
			Notes:     db.TextPtr(kot.Notes),
			CreatedBy: &actorID,
		})
		if err != nil {
			return err
		}
		for _, it := range newItems {
			var varBytes []byte
			if it.SelectedVariant != nil {
				varBytes, _ = json.Marshal(it.SelectedVariant)
			}
			modBytes, _ := json.Marshal(it.SelectedModifiers)
			if len(it.SelectedModifiers) == 0 {
				modBytes = []byte("[]")
			}
			if _, err := q.CreateOrderItem(ctx, sqlc.CreateOrderItemParams{
				TenantID:        tenantID,
				OrderID:         ord.OrderID,
				KotID:           &createdKOT.KotID,
				MenuItemID:      it.MenuItemID,
				ItemName:        it.ItemName,
				HsnSacCode:      it.HSNSACCode,
				Quantity:        it.Quantity,
				UnitPricePaise:  it.UnitPricePaise,
				TaxRateBps:      it.TaxRateBps,
				SubtotalPaise:   it.SubtotalPaise,
				TaxPaise:        it.TaxPaise,
				TotalPaise:      it.TotalPaise,
				SelectedVariant: varBytes,
				Column14:        modBytes,
				Notes:           db.TextPtr(it.Notes),
			}); err != nil {
				return err
			}
		}
		updatedOrd, err := q.UpdateOrderTotalsAndStatus(ctx, sqlc.UpdateOrderTotalsAndStatusParams{
			TenantID:      tenantID,
			OrderID:       ord.OrderID,
			Status:        ord.Status,
			SubtotalPaise: ord.SubtotalPaise,
			DiscountPaise: ord.DiscountPaise,
			TaxPaise:      ord.TaxPaise,
			TotalPaise:    ord.TotalPaise,
		})
		if err != nil {
			return err
		}
		outOrder = mapOrderFields(
			updatedOrd.OrderID, updatedOrd.TenantID, updatedOrd.OutletID, updatedOrd.OrderNumber, updatedOrd.OrderType,
			updatedOrd.TableID, updatedOrd.TableLabel, updatedOrd.CustomerUserID, updatedOrd.CustomerName, updatedOrd.CustomerMobile,
			updatedOrd.Status, updatedOrd.SubtotalPaise, updatedOrd.DiscountPaise, updatedOrd.TaxPaise, updatedOrd.TotalPaise,
			updatedOrd.Notes, updatedOrd.CreatedBy, updatedOrd.CreatedAt, updatedOrd.UpdatedAt,
		)
		outKOT = mapKOT(createdKOT)
		outKOT.OrderNumber = outOrder.OrderNumber
		outKOT.OrderType = outOrder.OrderType
		outKOT.TableLabel = outOrder.TableLabel
		outKOT.TableID = outOrder.TableID
		return nil
	})
	return outOrder, outKOT, err
}

func (r *PostgresRepository) ListActiveKOTsByOutlet(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]KOT, error) {
	var out []KOT
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListActiveKOTsByOutlet(ctx, sqlc.ListActiveKOTsByOutletParams{
			TenantID: tenantID,
			OutletID: outletID,
		})
		if err != nil {
			return err
		}
		out = make([]KOT, 0, len(rows))
		for _, k := range rows {
			out = append(out, KOT{
				KOTID:       k.KotID,
				TenantID:    k.TenantID,
				OutletID:    k.OutletID,
				OrderID:     k.OrderID,
				KOTNumber:   k.KotNumber,
				Status:      k.Status,
				Items:       db.JSONBytes(k.Items),
				Notes:       db.PtrFromText(k.Notes),
				OrderNumber: k.OrderNumber,
				OrderType:   k.OrderType,
				TableLabel:  db.PtrFromText(k.TableLabel),
				TableID:     k.TableID,
				CreatedBy:   k.CreatedBy,
				CreatedAt:   k.CreatedAt,
				UpdatedAt:   k.UpdatedAt,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpdateKOTStatus(ctx context.Context, tenantID, actorID, kotID uuid.UUID, status string) (KOT, error) {
	var out KOT
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		k, err := q.UpdateKOTStatus(ctx, sqlc.UpdateKOTStatusParams{
			TenantID: tenantID,
			KotID:    kotID,
			Status:   status,
		})
		if err != nil {
			return err
		}
		ord, err := q.GetOrder(ctx, sqlc.GetOrderParams{TenantID: tenantID, OrderID: k.OrderID})
		if err == nil && ord.Status != "billed" && ord.Status != "cancelled" {
			kots, kErr := q.ListKOTsByOrder(ctx, sqlc.ListKOTsByOrderParams{TenantID: tenantID, OrderID: k.OrderID})
			if kErr == nil {
				hasInFlight := false
				hasReadyOrServed := false
				for _, item := range kots {
					switch item.Status {
					case "pending", "preparing":
						hasInFlight = true
					case "ready", "served":
						hasReadyOrServed = true
					}
				}
				nextOrdStatus := ord.Status
				if hasInFlight {
					nextOrdStatus = "in_kitchen"
				} else if hasReadyOrServed {
					nextOrdStatus = "ready"
				}
				if nextOrdStatus != ord.Status {
					_, _ = q.UpdateOrderTotalsAndStatus(ctx, sqlc.UpdateOrderTotalsAndStatusParams{
						TenantID:      tenantID,
						OrderID:       ord.OrderID,
						Status:        nextOrdStatus,
						SubtotalPaise: ord.SubtotalPaise,
						DiscountPaise: ord.DiscountPaise,
						TaxPaise:      ord.TaxPaise,
						TotalPaise:    ord.TotalPaise,
					})
				}
			}
		}
		out = mapKOT(k)
		if err == nil {
			out.OrderNumber = ord.OrderNumber
			out.OrderType = ord.OrderType
			out.TableLabel = db.PtrFromText(ord.TableLabel)
			out.TableID = ord.TableID
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) CreateFinalizedInvoice(ctx context.Context, tenantID, actorID uuid.UUID, prefix string, inv Invoice, items []InvoiceItem, payments []Payment, markOrderBilled bool) (Invoice, error) {
	var out Invoice
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		seq, err := q.NextInvoiceSeq(ctx, sqlc.NextInvoiceSeqParams{
			PTenantID: tenantID,
			PFyCode:   inv.FYCode,
		})
		if err != nil {
			return err
		}
		invNumber := FormatInvoiceNumber(prefix, inv.DocumentType, inv.FYCode, seq)

		created, err := q.CreateInvoice(ctx, sqlc.CreateInvoiceParams{
			TenantID:        tenantID,
			OutletID:        inv.OutletID,
			OrderID:         inv.OrderID,
			DocumentType:    inv.DocumentType,
			ParentInvoiceID: inv.ParentInvoiceID,
			FyCode:          inv.FYCode,
			SequenceNumber:  seq,
			InvoiceNumber:   invNumber,
			CustomerUserID:  inv.CustomerUserID,
			CustomerName:    inv.CustomerName,
			CustomerMobile:  db.TextPtr(inv.CustomerMobile),
			CustomerGstin:   db.TextPtr(inv.CustomerGSTIN),
			SellerGstin:     db.TextPtr(inv.SellerGSTIN),
			PlaceOfSupply:   inv.PlaceOfSupply,
			SubtotalPaise:   inv.SubtotalPaise,
			DiscountPaise:   inv.DiscountPaise,
			CgstPaise:       inv.CGSTPaise,
			SgstPaise:       inv.SGSTPaise,
			IgstPaise:       inv.IGSTPaise,
			TotalTaxPaise:   inv.TotalTaxPaise,
			RoundOffPaise:   inv.RoundOffPaise,
			TotalPaise:      inv.TotalPaise,
			IssuedBy:        &actorID,
			Notes:           db.TextPtr(inv.Notes),
			Column25:        db.JSONBytes(inv.Metadata),
		})
		if err != nil {
			return err
		}

		savedItems := make([]InvoiceItem, 0, len(items))
		for _, it := range items {
			row, err := q.CreateInvoiceItem(ctx, sqlc.CreateInvoiceItemParams{
				TenantID:       tenantID,
				InvoiceID:      created.InvoiceID,
				MenuItemID:     it.MenuItemID,
				ItemName:       it.ItemName,
				HsnSacCode:     it.HSNSACCode,
				Quantity:       it.Quantity,
				UnitPricePaise: it.UnitPricePaise,
				DiscountPaise:  it.DiscountPaise,
				TaxablePaise:   it.TaxablePaise,
				TaxRateBps:     it.TaxRateBps,
				CgstPaise:      it.CGSTPaise,
				SgstPaise:      it.SGSTPaise,
				IgstPaise:      it.IGSTPaise,
				TotalPaise:     it.TotalPaise,
			})
			if err != nil {
				return err
			}
			savedItems = append(savedItems, mapInvoiceItem(row))
		}

		savedPayments := make([]Payment, 0, len(payments))
		for _, p := range payments {
			row, err := q.CreatePayment(ctx, sqlc.CreatePaymentParams{
				TenantID:        tenantID,
				InvoiceID:       created.InvoiceID,
				PaymentMethod:   p.PaymentMethod,
				AmountPaise:     p.AmountPaise,
				Status:          p.Status,
				ReferenceNumber: db.TextPtr(p.ReferenceNumber),
				CollectedBy:     &actorID,
				Column8:         db.JSONBytes(p.Metadata),
			})
			if err != nil {
				return err
			}
			savedPayments = append(savedPayments, mapPayment(row))
		}

		if markOrderBilled && inv.OrderID != nil {
			ord, err := q.GetOrder(ctx, sqlc.GetOrderParams{TenantID: tenantID, OrderID: *inv.OrderID})
			if err != nil {
				return err
			}
			if _, err := q.UpdateOrderTotalsAndStatus(ctx, sqlc.UpdateOrderTotalsAndStatusParams{
				TenantID:      tenantID,
				OrderID:       ord.OrderID,
				Status:        "billed",
				SubtotalPaise: ord.SubtotalPaise,
				DiscountPaise: ord.DiscountPaise,
				TaxPaise:      ord.TaxPaise,
				TotalPaise:    ord.TotalPaise,
			}); err != nil {
				return err
			}
		}

		out = mapInvoice(created)
		out.Items = savedItems
		out.Payments = savedPayments
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetInvoiceWithDetails(ctx context.Context, tenantID, invoiceID uuid.UUID) (Invoice, error) {
	inv, err := r.store.Queries.GetInvoice(ctx, sqlc.GetInvoiceParams{TenantID: tenantID, InvoiceID: invoiceID})
	if err != nil {
		return Invoice{}, err
	}
	items, err := r.store.Queries.ListInvoiceItems(ctx, sqlc.ListInvoiceItemsParams{TenantID: tenantID, InvoiceID: invoiceID})
	if err != nil {
		return Invoice{}, err
	}
	pmts, err := r.store.Queries.ListPaymentsByInvoice(ctx, sqlc.ListPaymentsByInvoiceParams{TenantID: tenantID, InvoiceID: invoiceID})
	if err != nil {
		return Invoice{}, err
	}
	out := mapInvoice(inv)
	out.Items = make([]InvoiceItem, 0, len(items))
	for _, it := range items {
		out.Items = append(out.Items, mapInvoiceItem(it))
	}
	out.Payments = make([]Payment, 0, len(pmts))
	for _, p := range pmts {
		out.Payments = append(out.Payments, mapPayment(p))
	}
	return out, nil
}

func (r *PostgresRepository) ListInvoices(ctx context.Context, tenantID, actorID uuid.UUID, outletID *uuid.UUID, docType *string, limit, offset int32) ([]Invoice, error) {
	var out []Invoice
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListInvoices(ctx, sqlc.ListInvoicesParams{
			TenantID:     tenantID,
			Limit:        limit,
			Offset:       offset,
			OutletID:     outletID,
			DocumentType: db.TextPtr(docType),
		})
		if err != nil {
			return err
		}
		out = make([]Invoice, 0, len(rows))
		for _, inv := range rows {
			out = append(out, mapInvoice(inv))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) SumCreditNotesForInvoice(ctx context.Context, tenantID, parentInvoiceID uuid.UUID) (int64, error) {
	return r.store.Queries.SumCreditNotesForInvoice(ctx, sqlc.SumCreditNotesForInvoiceParams{
		TenantID:        tenantID,
		ParentInvoiceID: &parentInvoiceID,
	})
}

func (r *PostgresRepository) SumCapturedPaymentsForInvoice(ctx context.Context, tenantID, invoiceID uuid.UUID) (int64, error) {
	return r.store.Queries.SumCapturedPaymentsForInvoice(ctx, sqlc.SumCapturedPaymentsForInvoiceParams{
		TenantID:  tenantID,
		InvoiceID: invoiceID,
	})
}

func (r *PostgresRepository) AddPayments(ctx context.Context, tenantID, actorID, invoiceID uuid.UUID, payments []Payment) ([]Payment, error) {
	var out []Payment
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		out = make([]Payment, 0, len(payments))
		for _, p := range payments {
			row, err := q.CreatePayment(ctx, sqlc.CreatePaymentParams{
				TenantID:        tenantID,
				InvoiceID:       invoiceID,
				PaymentMethod:   p.PaymentMethod,
				AmountPaise:     p.AmountPaise,
				Status:          p.Status,
				ReferenceNumber: db.TextPtr(p.ReferenceNumber),
				CollectedBy:     &actorID,
				Column8:         json.RawMessage(`{}`),
			})
			if err != nil {
				return err
			}
			out = append(out, mapPayment(row))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListInvoicesByOutletRange(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]Invoice, error) {
	var out []Invoice
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListInvoicesByOutletRange(ctx, sqlc.ListInvoicesByOutletRangeParams{
			TenantID:   tenantID,
			OutletID:   outletID,
			IssuedAt:   fromUTC,
			IssuedAt_2: toUTC,
		})
		if err != nil {
			return err
		}
		out = make([]Invoice, 0, len(rows))
		for _, inv := range rows {
			out = append(out, mapInvoice(inv))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListInvoiceItemsByOutletRange(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]InvoiceItemWithDocType, error) {
	var out []InvoiceItemWithDocType
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListInvoiceItemsByOutletRange(ctx, sqlc.ListInvoiceItemsByOutletRangeParams{
			TenantID:   tenantID,
			OutletID:   outletID,
			IssuedAt:   fromUTC,
			IssuedAt_2: toUTC,
		})
		if err != nil {
			return err
		}
		out = make([]InvoiceItemWithDocType, 0, len(rows))
		for _, row := range rows {
			out = append(out, InvoiceItemWithDocType{
				InvoiceItem: InvoiceItem{
					InvoiceItemID:  row.InvoiceItemID,
					TenantID:       row.TenantID,
					InvoiceID:      row.InvoiceID,
					MenuItemID:     row.MenuItemID,
					ItemName:       row.ItemName,
					HSNSACCode:     row.HsnSacCode,
					Quantity:       row.Quantity,
					UnitPricePaise: row.UnitPricePaise,
					DiscountPaise:  row.DiscountPaise,
					TaxablePaise:   row.TaxablePaise,
					TaxRateBps:     row.TaxRateBps,
					CGSTPaise:      row.CgstPaise,
					SGSTPaise:      row.SgstPaise,
					IGSTPaise:      row.IgstPaise,
					TotalPaise:     row.TotalPaise,
					CreatedAt:      row.CreatedAt,
				},
				DocumentType: row.DocumentType,
			})
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListPaymentsByOutletRange(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]Payment, error) {
	var out []Payment
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		rows, err := q.ListPaymentsByOutletRange(ctx, sqlc.ListPaymentsByOutletRangeParams{
			TenantID:   tenantID,
			OutletID:   outletID,
			IssuedAt:   fromUTC,
			IssuedAt_2: toUTC,
		})
		if err != nil {
			return err
		}
		out = make([]Payment, 0, len(rows))
		for _, p := range rows {
			out = append(out, mapPayment(p))
		}
		return nil
	})
	return out, err
}
