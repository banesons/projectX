package pos

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/core"
	"projectx/backend/internal/httpx"
)

func validateVariantsAndModifiers(variants []MenuItemVariant, groups []ModifierGroup) ([]MenuItemVariant, []ModifierGroup, error) {
	cleanVars := make([]MenuItemVariant, 0, len(variants))
	seenVar := make(map[string]bool, len(variants))
	for _, v := range variants {
		code := strings.ToUpper(strings.TrimSpace(v.Code))
		label := strings.TrimSpace(v.Label)
		if code == "" || label == "" {
			return nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_variant", "variant code and label are required")
		}
		if v.PricePaise < 0 {
			return nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_variant_price", "variant price_paise must be non-negative")
		}
		if seenVar[code] {
			return nil, nil, httpx.NewError(http.StatusBadRequest, "duplicate_variant", "duplicate variant code: "+code)
		}
		seenVar[code] = true
		cleanVars = append(cleanVars, MenuItemVariant{
			Code:       code,
			Label:      label,
			PricePaise: v.PricePaise,
		})
	}

	cleanGroups := make([]ModifierGroup, 0, len(groups))
	seenMod := make(map[string]bool)
	for _, g := range groups {
		gName := strings.TrimSpace(g.Name)
		if gName == "" {
			return nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_modifier_group", "modifier group name is required")
		}
		if g.MaxSelect < 0 {
			return nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_modifier_group", "modifier group max_select cannot be negative")
		}
		cleanOpts := make([]ModifierOption, 0, len(g.Options))
		for _, opt := range g.Options {
			code := strings.ToUpper(strings.TrimSpace(opt.Code))
			label := strings.TrimSpace(opt.Label)
			if code == "" || label == "" {
				return nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_modifier_option", "modifier option code and label are required")
			}
			if opt.PriceDeltaPaise < 0 {
				return nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_modifier_price", "modifier price_delta_paise must be non-negative")
			}
			if seenMod[code] {
				return nil, nil, httpx.NewError(http.StatusBadRequest, "duplicate_modifier", "duplicate modifier code: "+code)
			}
			seenMod[code] = true
			cleanOpts = append(cleanOpts, ModifierOption{
				Code:            code,
				Label:           label,
				PriceDeltaPaise: opt.PriceDeltaPaise,
			})
		}
		cleanGroups = append(cleanGroups, ModifierGroup{
			Name:      gName,
			MaxSelect: g.MaxSelect,
			Options:   cleanOpts,
		})
	}
	return cleanVars, cleanGroups, nil
}

func resolveItemPricing(m MenuItem, variantCode *string, modifierCodes []string) (int64, string, *MenuItemVariant, []ModifierOption, []string, error) {
	basePaise := m.PricePaise
	formattedName := m.Name
	var selectedVariant *MenuItemVariant

	if variantCode != nil && strings.TrimSpace(*variantCode) != "" {
		want := strings.ToUpper(strings.TrimSpace(*variantCode))
		found := false
		for _, v := range m.Variants {
			if strings.ToUpper(strings.TrimSpace(v.Code)) == want {
				vCopy := v
				selectedVariant = &vCopy
				basePaise = v.PricePaise
				formattedName += fmt.Sprintf(" (%s)", v.Label)
				found = true
				break
			}
		}
		if !found {
			return 0, "", nil, nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_variant", "unknown variant_code "+want+" for "+m.Name)
		}
	}

	type modLookup struct {
		groupIdx int
		opt      ModifierOption
	}
	optMap := make(map[string]modLookup)
	for gi, g := range m.ModifierGroups {
		for _, opt := range g.Options {
			optMap[strings.ToUpper(strings.TrimSpace(opt.Code))] = modLookup{groupIdx: gi, opt: opt}
		}
	}

	selectedMods := make([]ModifierOption, 0, len(modifierCodes))
	modLabels := make([]string, 0, len(modifierCodes))
	groupCounts := make(map[int]int32)
	seenSelected := make(map[string]bool)
	var deltaSum int64

	for _, rawCode := range modifierCodes {
		code := strings.ToUpper(strings.TrimSpace(rawCode))
		if code == "" || seenSelected[code] {
			continue
		}
		match, ok := optMap[code]
		if !ok {
			return 0, "", nil, nil, nil, httpx.NewError(http.StatusBadRequest, "invalid_modifier", "unknown modifier_code "+code+" for "+m.Name)
		}
		seenSelected[code] = true
		groupCounts[match.groupIdx]++
		maxSel := m.ModifierGroups[match.groupIdx].MaxSelect
		if maxSel > 0 && groupCounts[match.groupIdx] > maxSel {
			return 0, "", nil, nil, nil, httpx.NewError(http.StatusBadRequest, "modifier_limit_exceeded", fmt.Sprintf("modifier group %q allows at most %d selection(s)", m.ModifierGroups[match.groupIdx].Name, maxSel))
		}
		selectedMods = append(selectedMods, match.opt)
		modLabels = append(modLabels, match.opt.Label)
		deltaSum += match.opt.PriceDeltaPaise
	}

	if len(modLabels) > 0 {
		formattedName += " + " + strings.Join(modLabels, " + ")
	}
	return basePaise + deltaSum, formattedName, selectedVariant, selectedMods, modLabels, nil
}

// UpdateMenuItem updates an existing menu item's price, availability, variants, or modifier groups.
func (s *Service) UpdateMenuItem(ctx context.Context, tenantID, actorID, itemID uuid.UUID, req UpdateMenuItemRequest) (MenuItem, error) {
	if req.PricePaise != nil && *req.PricePaise < 0 {
		return MenuItem{}, httpx.NewError(http.StatusBadRequest, "invalid_price", "price_paise must be non-negative")
	}
	if req.TaxRateBps != nil && (*req.TaxRateBps < 0 || *req.TaxRateBps > 10000) {
		return MenuItem{}, httpx.NewError(http.StatusBadRequest, "invalid_tax_rate", "tax_rate_bps must be between 0 and 10000")
	}
	existing, err := s.repo.GetMenuItem(ctx, tenantID, itemID)
	if err != nil {
		return MenuItem{}, err
	}
	varsToCheck := existing.Variants
	if req.Variants != nil {
		varsToCheck = *req.Variants
	}
	modsToCheck := existing.ModifierGroups
	if req.ModifierGroups != nil {
		modsToCheck = *req.ModifierGroups
	}
	cleanVars, cleanMods, err := validateVariantsAndModifiers(varsToCheck, modsToCheck)
	if err != nil {
		return MenuItem{}, err
	}
	if req.Variants != nil {
		req.Variants = &cleanVars
	}
	if req.ModifierGroups != nil {
		req.ModifierGroups = &cleanMods
	}
	return s.repo.UpdateMenuItem(ctx, tenantID, actorID, itemID, req)
}

// CreateTable creates a dine-in floor table under an outlet.
func (s *Service) CreateTable(ctx context.Context, tenantID, actorID uuid.UUID, req CreateTableRequest) (Table, error) {
	req.TableCode = strings.ToUpper(strings.TrimSpace(req.TableCode))
	req.FloorSection = strings.TrimSpace(req.FloorSection)
	if req.FloorSection == "" {
		req.FloorSection = "Main Hall"
	}
	if req.OutletID == uuid.Nil || req.TableCode == "" {
		return Table{}, httpx.NewError(http.StatusBadRequest, "invalid_table", "outlet_id and table_code are required")
	}
	if req.Capacity <= 0 {
		req.Capacity = 4
	}
	if _, err := s.repo.GetOutlet(ctx, tenantID, req.OutletID); err != nil {
		return Table{}, err
	}
	return s.repo.CreateTable(ctx, tenantID, actorID, req)
}

// ListTablesWithStatus returns all outlet tables enriched with live occupancy status (free | occupied | ready).
func (s *Service) ListTablesWithStatus(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]Table, error) {
	if _, err := s.repo.GetOutlet(ctx, tenantID, outletID); err != nil {
		return nil, err
	}
	return s.repo.ListTablesWithActiveOrders(ctx, tenantID, actorID, outletID)
}

// UpdateTable edits a floor table's section, code, capacity, sort order, or active status.
func (s *Service) UpdateTable(ctx context.Context, tenantID, actorID, tableID uuid.UUID, req UpdateTableRequest) (Table, error) {
	if req.TableCode != nil {
		c := strings.ToUpper(strings.TrimSpace(*req.TableCode))
		if c == "" {
			return Table{}, httpx.NewError(http.StatusBadRequest, "invalid_table_code", "table_code cannot be empty")
		}
		req.TableCode = &c
	}
	if req.Capacity != nil && *req.Capacity <= 0 {
		return Table{}, httpx.NewError(http.StatusBadRequest, "invalid_capacity", "capacity must be positive")
	}
	return s.repo.UpdateTable(ctx, tenantID, actorID, tableID, req)
}

// SoftDisableTable disables a table without removing historical order links.
func (s *Service) SoftDisableTable(ctx context.Context, tenantID, actorID, tableID uuid.UUID) (Table, error) {
	return s.repo.SoftDisableTable(ctx, tenantID, actorID, tableID)
}

// ListActiveKOTs returns pending, preparing, and ready KOTs for an outlet's Kitchen Display screen.
func (s *Service) ListActiveKOTs(ctx context.Context, tenantID, actorID, outletID uuid.UUID) ([]KOT, error) {
	if _, err := s.repo.GetOutlet(ctx, tenantID, outletID); err != nil {
		return nil, err
	}
	return s.repo.ListActiveKOTsByOutlet(ctx, tenantID, actorID, outletID)
}

func (s *Service) broadcastKOTEvent(ctx context.Context, eventType string, kot KOT) {
	if s.sseHub == nil {
		return
	}
	tableTag := kot.OrderType
	if kot.TableLabel != nil && *kot.TableLabel != "" {
		tableTag = *kot.TableLabel
	}
	_ = s.sseHub.Notify(ctx, core.NotificationEvent{
		TenantID:      kot.TenantID,
		Type:          eventType,
		Title:         fmt.Sprintf("%s (%s)", kot.KOTNumber, tableTag),
		Body:          fmt.Sprintf("KOT %s is %s", kot.KOTNumber, kot.Status),
		BroadcastDesk: true,
		Payload: map[string]any{
			"kot_id":       kot.KOTID,
			"outlet_id":    kot.OutletID,
			"order_id":     kot.OrderID,
			"kot_number":   kot.KOTNumber,
			"status":       kot.Status,
			"order_number": kot.OrderNumber,
			"order_type":   kot.OrderType,
			"table_label":  kot.TableLabel,
			"table_id":     kot.TableID,
			"items":        kot.Items,
			"notes":        kot.Notes,
			"created_at":   kot.CreatedAt,
			"updated_at":   kot.UpdatedAt,
		},
	})
}

// GetZReport computes daily integer-paise sales, GST, credit notes, payment splits, and top items in Asia/Kolkata.
func (s *Service) GetZReport(ctx context.Context, tenantID, actorID, outletID uuid.UUID, dateStr string) (ZReportResponse, error) {
	outlet, err := s.repo.GetOutlet(ctx, tenantID, outletID)
	if err != nil {
		return ZReportResponse{}, err
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+30*60)
	}
	targetDateStr := strings.TrimSpace(dateStr)
	if targetDateStr == "" {
		targetDateStr = s.nowFn().In(loc).Format("2006-01-02")
	}
	dayStartLocal, err := time.ParseInLocation("2006-01-02", targetDateStr, loc)
	if err != nil {
		return ZReportResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_date", "date must be YYYY-MM-DD")
	}
	fromUTC := dayStartLocal.UTC()
	toUTC := dayStartLocal.AddDate(0, 0, 1).UTC()

	invoices, err := s.repo.ListInvoicesByOutletRange(ctx, tenantID, actorID, outletID, fromUTC, toUTC)
	if err != nil {
		return ZReportResponse{}, err
	}
	invItems, err := s.repo.ListInvoiceItemsByOutletRange(ctx, tenantID, actorID, outletID, fromUTC, toUTC)
	if err != nil {
		return ZReportResponse{}, err
	}
	payments, err := s.repo.ListPaymentsByOutletRange(ctx, tenantID, actorID, outletID, fromUTC, toUTC)
	if err != nil {
		return ZReportResponse{}, err
	}

	resp := ZReportResponse{
		OutletID:         outlet.OutletID,
		OutletName:       outlet.Name,
		OutletCode:       outlet.Code,
		Date:             targetDateStr,
		Timezone:         "Asia/Kolkata",
		PaymentsByMethod: []ZReportPaymentTotal{},
		TopItems:         []ZReportTopItem{},
	}

	paidByInvoice := make(map[uuid.UUID]int64)
	pmtAgg := make(map[string]*ZReportPaymentTotal)
	for _, p := range payments {
		if p.Status == "captured" {
			paidByInvoice[p.InvoiceID] += p.AmountPaise
			resp.TotalCollectedPaise += p.AmountPaise
			agg, ok := pmtAgg[p.PaymentMethod]
			if !ok {
				agg = &ZReportPaymentTotal{PaymentMethod: p.PaymentMethod}
				pmtAgg[p.PaymentMethod] = agg
			}
			agg.AmountPaise += p.AmountPaise
			agg.Count++
		}
	}

	creditedByParent := make(map[uuid.UUID]int64)
	for _, inv := range invoices {
		if inv.DocumentType == "credit_note" {
			resp.CreditNoteCount++
			absTot := inv.TotalPaise
			if absTot < 0 {
				absTot = -absTot
			}
			resp.CreditNotesPaise += absTot
			if inv.ParentInvoiceID != nil {
				creditedByParent[*inv.ParentInvoiceID] += absTot
			}
		} else {
			resp.TaxInvoiceCount++
			resp.GrossSalesPaise += inv.SubtotalPaise
			resp.DiscountsPaise += inv.DiscountPaise
		}
		resp.NetTaxablePaise += inv.SubtotalPaise - inv.DiscountPaise
		resp.CGSTPaise += inv.CGSTPaise
		resp.SGSTPaise += inv.SGSTPaise
		resp.IGSTPaise += inv.IGSTPaise
		resp.TotalTaxPaise += inv.TotalTaxPaise
		resp.RoundOffPaise += inv.RoundOffPaise
		resp.NetBilledPaise += inv.TotalPaise
	}

	for _, inv := range invoices {
		if inv.DocumentType != "tax_invoice" {
			continue
		}
		due := inv.TotalPaise - paidByInvoice[inv.InvoiceID] - creditedByParent[inv.InvoiceID]
		if due > 0 {
			resp.OutstandingPaise += due
		}
	}

	for _, v := range pmtAgg {
		resp.PaymentsByMethod = append(resp.PaymentsByMethod, *v)
	}
	sort.Slice(resp.PaymentsByMethod, func(i, j int) bool {
		return resp.PaymentsByMethod[i].AmountPaise > resp.PaymentsByMethod[j].AmountPaise
	})

	itemAgg := make(map[string]*ZReportTopItem)
	for _, it := range invItems {
		if it.DocumentType != "tax_invoice" {
			continue
		}
		agg, ok := itemAgg[it.ItemName]
		if !ok {
			agg = &ZReportTopItem{ItemName: it.ItemName}
			itemAgg[it.ItemName] = agg
		}
		agg.Quantity += int64(it.Quantity)
		agg.GrossPaise += it.TotalPaise
	}
	for _, v := range itemAgg {
		resp.TopItems = append(resp.TopItems, *v)
	}
	sort.Slice(resp.TopItems, func(i, j int) bool {
		if resp.TopItems[i].Quantity != resp.TopItems[j].Quantity {
			return resp.TopItems[i].Quantity > resp.TopItems[j].Quantity
		}
		return resp.TopItems[i].GrossPaise > resp.TopItems[j].GrossPaise
	})
	if len(resp.TopItems) > 15 {
		resp.TopItems = resp.TopItems[:15]
	}

	return resp, nil
}

// GenerateGSTR1CSV builds a CA-ready GSTR-1 CSV export with exact decimal rupee formatting from integer paise.
func (s *Service) GenerateGSTR1CSV(ctx context.Context, tenantID, actorID, outletID uuid.UUID, fromStr, toStr string) ([]byte, string, error) {
	outlet, err := s.repo.GetOutlet(ctx, tenantID, outletID)
	if err != nil {
		return nil, "", err
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+30*60)
	}
	todayStr := s.nowFn().In(loc).Format("2006-01-02")
	fromClean := strings.TrimSpace(fromStr)
	if fromClean == "" {
		fromClean = todayStr
	}
	toClean := strings.TrimSpace(toStr)
	if toClean == "" {
		toClean = fromClean
	}
	fromLocal, err := time.ParseInLocation("2006-01-02", fromClean, loc)
	if err != nil {
		return nil, "", httpx.NewError(http.StatusBadRequest, "invalid_from_date", "from must be YYYY-MM-DD")
	}
	toLocal, err := time.ParseInLocation("2006-01-02", toClean, loc)
	if err != nil {
		return nil, "", httpx.NewError(http.StatusBadRequest, "invalid_to_date", "to must be YYYY-MM-DD")
	}
	if toLocal.Before(fromLocal) {
		return nil, "", httpx.NewError(http.StatusBadRequest, "invalid_date_range", "to date must be on or after from date")
	}
	fromUTC := fromLocal.UTC()
	toUTC := toLocal.AddDate(0, 0, 1).UTC()

	invoices, err := s.repo.ListInvoicesByOutletRange(ctx, tenantID, actorID, outletID, fromUTC, toUTC)
	if err != nil {
		return nil, "", err
	}
	items, err := s.repo.ListInvoiceItemsByOutletRange(ctx, tenantID, actorID, outletID, fromUTC, toUTC)
	if err != nil {
		return nil, "", err
	}

	itemsByInvoice := make(map[uuid.UUID][]InvoiceItemWithDocType)
	for _, it := range items {
		itemsByInvoice[it.InvoiceID] = append(itemsByInvoice[it.InvoiceID], it)
	}

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"Invoice Number",
		"Document Type",
		"Issue Date",
		"Customer Name",
		"Customer GSTIN",
		"Place of Supply",
		"HSN/SAC",
		"Taxable Value (INR)",
		"Tax Rate (%)",
		"CGST (INR)",
		"SGST (INR)",
		"IGST (INR)",
		"Invoice Total (INR)",
	})

	for _, inv := range invoices {
		invItems := itemsByInvoice[inv.InvoiceID]
		custGSTIN := ""
		if inv.CustomerGSTIN != nil {
			custGSTIN = *inv.CustomerGSTIN
		}
		issueDate := inv.IssuedAt.In(loc).Format("2006-01-02")

		if len(invItems) == 0 {
			_ = cw.Write([]string{
				inv.InvoiceNumber,
				inv.DocumentType,
				issueDate,
				inv.CustomerName,
				custGSTIN,
				inv.PlaceOfSupply,
				"996331",
				FormatPaiseINR(inv.SubtotalPaise - inv.DiscountPaise),
				"0",
				FormatPaiseINR(inv.CGSTPaise),
				FormatPaiseINR(inv.SGSTPaise),
				FormatPaiseINR(inv.IGSTPaise),
				FormatPaiseINR(inv.TotalPaise),
			})
			continue
		}

		type slabKey struct {
			hsn  string
			rate int32
		}
		type slabAgg struct {
			taxable int64
			cgst    int64
			sgst    int64
			igst    int64
		}
		order := make([]slabKey, 0)
		slabs := make(map[slabKey]*slabAgg)
		for _, it := range invItems {
			k := slabKey{hsn: it.HSNSACCode, rate: it.TaxRateBps}
			agg, ok := slabs[k]
			if !ok {
				agg = &slabAgg{}
				slabs[k] = agg
				order = append(order, k)
			}
			agg.taxable += it.TaxablePaise
			agg.cgst += it.CGSTPaise
			agg.sgst += it.SGSTPaise
			agg.igst += it.IGSTPaise
		}
		for _, k := range order {
			agg := slabs[k]
			_ = cw.Write([]string{
				inv.InvoiceNumber,
				inv.DocumentType,
				issueDate,
				inv.CustomerName,
				custGSTIN,
				inv.PlaceOfSupply,
				k.hsn,
				FormatPaiseINR(agg.taxable),
				FormatBPSPercent(k.rate),
				FormatPaiseINR(agg.cgst),
				FormatPaiseINR(agg.sgst),
				FormatPaiseINR(agg.igst),
				FormatPaiseINR(inv.TotalPaise),
			})
		}
	}

	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("gstr1_%s_%s_to_%s.csv", strings.ToLower(outlet.Code), fromClean, toClean)
	return buf.Bytes(), filename, nil
}
