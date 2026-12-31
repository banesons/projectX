package pos

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Outlet struct {
	OutletID      uuid.UUID       `json:"outlet_id"`
	TenantID      uuid.UUID       `json:"tenant_id"`
	Name          string          `json:"name"`
	Code          string          `json:"code"`
	GSTIN         *string         `json:"gstin,omitempty"`
	StateCode     string          `json:"state_code"`
	Address       *string         `json:"address,omitempty"`
	Phone         *string         `json:"phone,omitempty"`
	InvoicePrefix string          `json:"invoice_prefix"`
	IsActive      bool            `json:"is_active"`
	Settings      json.RawMessage `json:"settings"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type MenuCategory struct {
	CategoryID uuid.UUID `json:"category_id"`
	TenantID   uuid.UUID `json:"tenant_id"`
	OutletID   uuid.UUID `json:"outlet_id"`
	Name       string    `json:"name"`
	SortOrder  int32     `json:"sort_order"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type MenuItemVariant struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	PricePaise int64  `json:"price_paise"`
}

type ModifierOption struct {
	Code            string `json:"code"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"price_delta_paise"`
}

type ModifierGroup struct {
	Name      string           `json:"name"`
	MaxSelect int32            `json:"max_select"`
	Options   []ModifierOption `json:"options"`
}

type MenuItem struct {
	ItemID         uuid.UUID         `json:"item_id"`
	TenantID       uuid.UUID         `json:"tenant_id"`
	OutletID       uuid.UUID         `json:"outlet_id"`
	CategoryID     *uuid.UUID        `json:"category_id,omitempty"`
	SKU            string            `json:"sku"`
	Name           string            `json:"name"`
	Description    *string           `json:"description,omitempty"`
	PricePaise     int64             `json:"price_paise"`
	TaxRateBps     int32             `json:"tax_rate_bps"`
	HSNSACCode     string            `json:"hsn_sac_code"`
	IsVeg          bool              `json:"is_veg"`
	IsAvailable    bool              `json:"is_available"`
	Variants       []MenuItemVariant `json:"variants"`
	ModifierGroups []ModifierGroup   `json:"modifier_groups"`
	Metadata       json.RawMessage   `json:"metadata"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

type OrderItem struct {
	OrderItemID       uuid.UUID        `json:"order_item_id"`
	TenantID          uuid.UUID        `json:"tenant_id"`
	OrderID           uuid.UUID        `json:"order_id"`
	KOTID             *uuid.UUID       `json:"kot_id,omitempty"`
	MenuItemID        uuid.UUID        `json:"menu_item_id"`
	ItemName          string           `json:"item_name"`
	HSNSACCode        string           `json:"hsn_sac_code"`
	Quantity          int32            `json:"quantity"`
	UnitPricePaise    int64            `json:"unit_price_paise"`
	TaxRateBps        int32            `json:"tax_rate_bps"`
	SubtotalPaise     int64            `json:"subtotal_paise"`
	TaxPaise          int64            `json:"tax_paise"`
	TotalPaise        int64            `json:"total_paise"`
	SelectedVariant   *MenuItemVariant `json:"selected_variant,omitempty"`
	SelectedModifiers []ModifierOption `json:"selected_modifiers"`
	Notes             *string          `json:"notes,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
}

type KOT struct {
	KOTID       uuid.UUID       `json:"kot_id"`
	TenantID    uuid.UUID       `json:"tenant_id"`
	OutletID    uuid.UUID       `json:"outlet_id"`
	OrderID     uuid.UUID       `json:"order_id"`
	KOTNumber   string          `json:"kot_number"`
	Status      string          `json:"status"`
	Items       json.RawMessage `json:"items"`
	Notes       *string         `json:"notes,omitempty"`
	OrderNumber string          `json:"order_number,omitempty"`
	OrderType   string          `json:"order_type,omitempty"`
	TableLabel  *string         `json:"table_label,omitempty"`
	TableID     *uuid.UUID      `json:"table_id,omitempty"`
	CreatedBy   *uuid.UUID      `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type Table struct {
	TableID           uuid.UUID  `json:"table_id"`
	TenantID          uuid.UUID  `json:"tenant_id"`
	OutletID          uuid.UUID  `json:"outlet_id"`
	FloorSection      string     `json:"floor_section"`
	TableCode         string     `json:"table_code"`
	Capacity          int32      `json:"capacity"`
	SortOrder         int32      `json:"sort_order"`
	IsActive          bool       `json:"is_active"`
	OccupancyStatus   string     `json:"occupancy_status"` // free | occupied | ready
	ActiveOrderID     *uuid.UUID `json:"active_order_id,omitempty"`
	ActiveOrderNumber *string    `json:"active_order_number,omitempty"`
	RunningTotalPaise int64      `json:"running_total_paise"`
	OccupiedSince     *time.Time `json:"occupied_since,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Order struct {
	OrderID        uuid.UUID   `json:"order_id"`
	TenantID       uuid.UUID   `json:"tenant_id"`
	OutletID       uuid.UUID   `json:"outlet_id"`
	OrderNumber    string      `json:"order_number"`
	OrderType      string      `json:"order_type"`
	TableID        *uuid.UUID  `json:"table_id,omitempty"`
	TableLabel     *string     `json:"table_label,omitempty"`
	CustomerUserID *uuid.UUID  `json:"customer_user_id,omitempty"`
	CustomerName   *string     `json:"customer_name,omitempty"`
	CustomerMobile *string     `json:"customer_mobile,omitempty"`
	Status         string      `json:"status"`
	SubtotalPaise  int64       `json:"subtotal_paise"`
	DiscountPaise  int64       `json:"discount_paise"`
	TaxPaise       int64       `json:"tax_paise"`
	TotalPaise     int64       `json:"total_paise"`
	Notes          *string     `json:"notes,omitempty"`
	Items          []OrderItem `json:"items,omitempty"`
	KOTs           []KOT       `json:"kots,omitempty"`
	CreatedBy      *uuid.UUID  `json:"created_by,omitempty"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

type InvoiceItem struct {
	InvoiceItemID  uuid.UUID  `json:"invoice_item_id"`
	TenantID       uuid.UUID  `json:"tenant_id"`
	InvoiceID      uuid.UUID  `json:"invoice_id"`
	MenuItemID     *uuid.UUID `json:"menu_item_id,omitempty"`
	ItemName       string     `json:"item_name"`
	HSNSACCode     string     `json:"hsn_sac_code"`
	Quantity       int32      `json:"quantity"`
	UnitPricePaise int64      `json:"unit_price_paise"`
	DiscountPaise  int64      `json:"discount_paise"`
	TaxablePaise   int64      `json:"taxable_paise"`
	TaxRateBps     int32      `json:"tax_rate_bps"`
	CGSTPaise      int64      `json:"cgst_paise"`
	SGSTPaise      int64      `json:"sgst_paise"`
	IGSTPaise      int64      `json:"igst_paise"`
	TotalPaise     int64      `json:"total_paise"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Payment struct {
	PaymentID       uuid.UUID       `json:"payment_id"`
	TenantID        uuid.UUID       `json:"tenant_id"`
	InvoiceID       uuid.UUID       `json:"invoice_id"`
	PaymentMethod   string          `json:"payment_method"`
	AmountPaise     int64           `json:"amount_paise"`
	Status          string          `json:"status"`
	ReferenceNumber *string         `json:"reference_number,omitempty"`
	CollectedBy     *uuid.UUID      `json:"collected_by,omitempty"`
	PaidAt          time.Time       `json:"paid_at"`
	Metadata        json.RawMessage `json:"metadata"`
	CreatedAt       time.Time       `json:"created_at"`
}

type Invoice struct {
	InvoiceID       uuid.UUID       `json:"invoice_id"`
	TenantID        uuid.UUID       `json:"tenant_id"`
	OutletID        uuid.UUID       `json:"outlet_id"`
	OrderID         *uuid.UUID      `json:"order_id,omitempty"`
	DocumentType    string          `json:"document_type"`
	ParentInvoiceID *uuid.UUID      `json:"parent_invoice_id,omitempty"`
	FYCode          string          `json:"fy_code"`
	SequenceNumber  int64           `json:"sequence_number"`
	InvoiceNumber   string          `json:"invoice_number"`
	CustomerUserID  *uuid.UUID      `json:"customer_user_id,omitempty"`
	CustomerName    string          `json:"customer_name"`
	CustomerMobile  *string         `json:"customer_mobile,omitempty"`
	CustomerGSTIN   *string         `json:"customer_gstin,omitempty"`
	SellerGSTIN     *string         `json:"seller_gstin,omitempty"`
	PlaceOfSupply   string          `json:"place_of_supply"`
	SubtotalPaise   int64           `json:"subtotal_paise"`
	DiscountPaise   int64           `json:"discount_paise"`
	CGSTPaise       int64           `json:"cgst_paise"`
	SGSTPaise       int64           `json:"sgst_paise"`
	IGSTPaise       int64           `json:"igst_paise"`
	TotalTaxPaise   int64           `json:"total_tax_paise"`
	RoundOffPaise   int64           `json:"round_off_paise"`
	TotalPaise      int64           `json:"total_paise"`
	IsFinalized     bool            `json:"is_finalized"`
	IssuedBy        *uuid.UUID      `json:"issued_by,omitempty"`
	IssuedAt        time.Time       `json:"issued_at"`
	Notes           *string         `json:"notes,omitempty"`
	Metadata        json.RawMessage `json:"metadata"`
	Items           []InvoiceItem   `json:"items,omitempty"`
	Payments        []Payment       `json:"payments,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
}

// Requests

type CreateOutletRequest struct {
	Name          string          `json:"name"`
	Code          string          `json:"code"`
	GSTIN         *string         `json:"gstin"`
	StateCode     string          `json:"state_code"`
	Address       *string         `json:"address"`
	Phone         *string         `json:"phone"`
	InvoicePrefix string          `json:"invoice_prefix"`
	Settings      json.RawMessage `json:"settings"`
}

type CreateMenuCategoryRequest struct {
	OutletID  uuid.UUID `json:"outlet_id"`
	Name      string    `json:"name"`
	SortOrder int32     `json:"sort_order"`
}

type CreateMenuItemRequest struct {
	OutletID       uuid.UUID         `json:"outlet_id"`
	CategoryID     *uuid.UUID        `json:"category_id"`
	SKU            string            `json:"sku"`
	Name           string            `json:"name"`
	Description    *string           `json:"description"`
	PricePaise     int64             `json:"price_paise"`
	TaxRateBps     int32             `json:"tax_rate_bps"`
	HSNSACCode     string            `json:"hsn_sac_code"`
	IsVeg          *bool             `json:"is_veg"`
	IsAvailable    *bool             `json:"is_available"`
	Variants       []MenuItemVariant `json:"variants"`
	ModifierGroups []ModifierGroup   `json:"modifier_groups"`
	Metadata       json.RawMessage   `json:"metadata"`
}

type UpdateMenuItemRequest struct {
	CategoryID     *uuid.UUID         `json:"category_id"`
	Name           *string            `json:"name"`
	Description    *string            `json:"description"`
	PricePaise     *int64             `json:"price_paise"`
	TaxRateBps     *int32             `json:"tax_rate_bps"`
	HSNSACCode     *string            `json:"hsn_sac_code"`
	IsVeg          *bool              `json:"is_veg"`
	IsAvailable    *bool              `json:"is_available"`
	Variants       *[]MenuItemVariant `json:"variants"`
	ModifierGroups *[]ModifierGroup   `json:"modifier_groups"`
	Metadata       json.RawMessage    `json:"metadata"`
}

type CreateTableRequest struct {
	OutletID     uuid.UUID `json:"outlet_id"`
	FloorSection string    `json:"floor_section"`
	TableCode    string    `json:"table_code"`
	Capacity     int32     `json:"capacity"`
	SortOrder    int32     `json:"sort_order"`
}

type UpdateTableRequest struct {
	FloorSection *string `json:"floor_section"`
	TableCode    *string `json:"table_code"`
	Capacity     *int32  `json:"capacity"`
	SortOrder    *int32  `json:"sort_order"`
	IsActive     *bool   `json:"is_active"`
}

type OrderItemInput struct {
	MenuItemID    uuid.UUID `json:"menu_item_id"`
	Quantity      int32     `json:"quantity"`
	VariantCode   *string   `json:"variant_code"`
	ModifierCodes []string  `json:"modifier_codes"`
	Notes         *string   `json:"notes"`
}

type CreateOrderRequest struct {
	OutletID            uuid.UUID        `json:"outlet_id"`
	OrderType           string           `json:"order_type"`
	TableID             *uuid.UUID       `json:"table_id"`
	TableLabel          *string          `json:"table_label"`
	AllowDuplicateTable bool             `json:"allow_duplicate_table"`
	CustomerName        *string          `json:"customer_name"`
	CustomerMobile      *string          `json:"customer_mobile"`
	CustomerEmail       *string          `json:"customer_email"`
	DiscountPaise       int64            `json:"discount_paise"`
	Notes               *string          `json:"notes"`
	Items               []OrderItemInput `json:"items"`
}

type CreateKOTRequest struct {
	Notes *string          `json:"notes"`
	Items []OrderItemInput `json:"items"`
}

type UpdateKOTStatusRequest struct {
	Status string `json:"status"`
}

type PaymentInput struct {
	PaymentMethod   string          `json:"payment_method"`
	AmountPaise     int64           `json:"amount_paise"`
	ReferenceNumber *string         `json:"reference_number"`
	Metadata        json.RawMessage `json:"metadata"`
}

type CreateInvoiceRequest struct {
	OutletID       uuid.UUID        `json:"outlet_id"`
	OrderID        *uuid.UUID       `json:"order_id"`
	CustomerName   string           `json:"customer_name"`
	CustomerMobile *string          `json:"customer_mobile"`
	CustomerEmail  *string          `json:"customer_email"`
	CustomerGSTIN  *string          `json:"customer_gstin"`
	PlaceOfSupply  string           `json:"place_of_supply"`
	DiscountPaise  int64            `json:"discount_paise"`
	RoundToRupee   bool             `json:"round_to_rupee"`
	Notes          *string          `json:"notes"`
	Items          []OrderItemInput `json:"items"`
	Payments       []PaymentInput   `json:"payments"`
}

type CreateCreditNoteRequest struct {
	Reason      string `json:"reason"`
	Full        bool   `json:"full"`
	AmountPaise int64  `json:"amount_paise"`
}

type RecordPaymentsRequest struct {
	Payments []PaymentInput `json:"payments"`
}

type ZReportPaymentTotal struct {
	PaymentMethod string `json:"payment_method"`
	AmountPaise   int64  `json:"amount_paise"`
	Count         int    `json:"count"`
}

type ZReportTopItem struct {
	ItemName   string `json:"item_name"`
	Quantity   int64  `json:"quantity"`
	GrossPaise int64  `json:"gross_paise"`
}

type ZReportResponse struct {
	OutletID            uuid.UUID             `json:"outlet_id"`
	OutletName          string                `json:"outlet_name"`
	OutletCode          string                `json:"outlet_code"`
	Date                string                `json:"date"`
	Timezone            string                `json:"timezone"`
	TaxInvoiceCount     int                   `json:"tax_invoice_count"`
	CreditNoteCount     int                   `json:"credit_note_count"`
	GrossSalesPaise     int64                 `json:"gross_sales_paise"`
	DiscountsPaise      int64                 `json:"discounts_paise"`
	NetTaxablePaise     int64                 `json:"net_taxable_paise"`
	CGSTPaise           int64                 `json:"cgst_paise"`
	SGSTPaise           int64                 `json:"sgst_paise"`
	IGSTPaise           int64                 `json:"igst_paise"`
	TotalTaxPaise       int64                 `json:"total_tax_paise"`
	RoundOffPaise       int64                 `json:"round_off_paise"`
	NetBilledPaise      int64                 `json:"net_billed_paise"`
	CreditNotesPaise    int64                 `json:"credit_notes_paise"`
	TotalCollectedPaise int64                 `json:"total_collected_paise"`
	OutstandingPaise    int64                 `json:"outstanding_paise"`
	PaymentsByMethod    []ZReportPaymentTotal `json:"payments_by_method"`
	TopItems            []ZReportTopItem      `json:"top_items"`
}

type InvoiceItemWithDocType struct {
	InvoiceItem
	DocumentType string `json:"document_type"`
}
