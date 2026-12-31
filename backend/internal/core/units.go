package core

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"projectx/backend/internal/httpx"
)

// isTenantAdminRole reports whether the caller has tenant-wide unit administration rights.
func isTenantAdminRole(role string, isSuperAdmin bool) bool {
	return isSuperAdmin || role == "owner" || role == "admin"
}

func normalizeBulkUnitItem(item BulkUnitItem, row int) (BulkUnitItem, *BulkUnitError) {
	item.BlockTower = strings.TrimSpace(item.BlockTower)
	if item.BlockTower == "" {
		item.BlockTower = "Main"
	}
	item.Floor = strings.TrimSpace(item.Floor)
	if item.Floor == "" {
		item.Floor = "G"
	}
	item.UnitCode = strings.ToUpper(strings.TrimSpace(item.UnitCode))
	if item.UnitCode == "" {
		return item, &BulkUnitError{
			Row:     row,
			Field:   "unit_code",
			Message: "unit_code is required",
		}
	}
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		item.Name = item.UnitCode
	}
	item.UnitType = strings.ToLower(strings.TrimSpace(item.UnitType))
	if item.UnitType == "" {
		item.UnitType = "flat"
	}
	if !ValidUnitTypes[item.UnitType] {
		return item, &BulkUnitError{
			Row:      row,
			UnitCode: item.UnitCode,
			Field:    "unit_type",
			Message:  "unsupported unit_type: " + item.UnitType,
		}
	}
	item.OccupancyMode = strings.ToLower(strings.TrimSpace(item.OccupancyMode))
	if item.OccupancyMode == "" {
		item.OccupancyMode = "owner"
	}
	if !ValidOccupancyModes[item.OccupancyMode] {
		return item, &BulkUnitError{
			Row:      row,
			UnitCode: item.UnitCode,
			Field:    "occupancy_mode",
			Message:  "unsupported occupancy_mode: " + item.OccupancyMode,
		}
	}
	if len(item.Metadata) == 0 {
		item.Metadata = json.RawMessage(`{}`)
	} else {
		var obj map[string]any
		if err := json.Unmarshal(item.Metadata, &obj); err != nil || obj == nil {
			return item, &BulkUnitError{
				Row:      row,
				UnitCode: item.UnitCode,
				Field:    "metadata",
				Message:  "metadata must be a valid JSON object",
			}
		}
	}
	return item, nil
}

// CreateUnit creates a single spatial unit (tenant owner/admin/super_admin only).
func (s *Service) CreateUnit(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, req CreateUnitRequest) (Unit, error) {
	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		return Unit{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "only tenant owner or admin can create units")
	}
	norm, errItem := normalizeBulkUnitItem(BulkUnitItem{
		BlockTower:    req.BlockTower,
		Floor:         req.Floor,
		UnitCode:      req.UnitCode,
		Name:          req.Name,
		UnitType:      req.UnitType,
		OccupancyMode: req.OccupancyMode,
		IsActive:      req.IsActive,
		Metadata:      req.Metadata,
	}, 1)
	if errItem != nil {
		return Unit{}, httpx.NewError(http.StatusBadRequest, "invalid_unit", errItem.Message, errItem)
	}
	return s.repo.CreateUnit(ctx, tenantID, actorID, CreateUnitRequest{
		BlockTower:    norm.BlockTower,
		Floor:         norm.Floor,
		UnitCode:      norm.UnitCode,
		Name:          norm.Name,
		UnitType:      norm.UnitType,
		OccupancyMode: norm.OccupancyMode,
		IsActive:      norm.IsActive,
		Metadata:      norm.Metadata,
	})
}

// GetUnit returns a unit by ID within the tenant.
func (s *Service) GetUnit(ctx context.Context, tenantID, unitID uuid.UUID) (Unit, error) {
	return s.repo.GetUnitByID(ctx, tenantID, unitID)
}

// ListUnits lists tenant units filtered by block_tower, floor, occupancy_mode, and search.
func (s *Service) ListUnits(ctx context.Context, tenantID uuid.UUID, blockTower, floor, occupancyMode, search *string, limit, offset int32) ([]Unit, error) {
	return s.repo.ListUnits(ctx, tenantID, cleanPtr(blockTower), cleanPtr(floor), cleanPtr(occupancyMode), cleanPtr(search), limit, offset)
}

// ListPublicActiveUnits returns active unit metadata (no resident PII) for public Gate QR flow.
func (s *Service) ListPublicActiveUnits(ctx context.Context, tenantID uuid.UUID) ([]PublicUnit, error) {
	return s.repo.ListPublicActiveUnits(ctx, tenantID)
}

// UpdateUnit updates a unit while enforcing role delegation:
// - Tenant owner/admin/super_admin may update any unit field.
// - Unit member_admin may switch occupancy_mode (owner <-> tenant / vacant) on their unit.
func (s *Service) UpdateUnit(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID, req UpdateUnitRequest) (Unit, error) {
	req.BlockTower = strings.TrimSpace(req.BlockTower)
	req.Floor = strings.TrimSpace(req.Floor)
	req.UnitCode = strings.ToUpper(strings.TrimSpace(req.UnitCode))
	req.Name = strings.TrimSpace(req.Name)
	req.UnitType = strings.ToLower(strings.TrimSpace(req.UnitType))
	req.OccupancyMode = strings.ToLower(strings.TrimSpace(req.OccupancyMode))

	if req.UnitType != "" && !ValidUnitTypes[req.UnitType] {
		return Unit{}, httpx.NewError(http.StatusBadRequest, "invalid_unit_type", "unsupported unit_type")
	}
	if req.OccupancyMode != "" && !ValidOccupancyModes[req.OccupancyMode] {
		return Unit{}, httpx.NewError(http.StatusBadRequest, "invalid_occupancy_mode", "unsupported occupancy_mode")
	}
	if len(req.Metadata) > 0 {
		var obj map[string]any
		if err := json.Unmarshal(req.Metadata, &obj); err != nil || obj == nil {
			return Unit{}, httpx.NewError(http.StatusBadRequest, "invalid_metadata", "metadata must be a valid JSON object")
		}
	}

	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		um, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, actorID)
		if err != nil || !um.IsActive || um.Role != "member_admin" {
			return Unit{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "only tenant admin or unit member_admin can update this unit")
		}
		if req.BlockTower != "" || req.Floor != "" || req.UnitCode != "" || req.UnitType != "" || req.IsActive != nil {
			return Unit{}, httpx.NewError(http.StatusForbidden, "delegation_restricted", "member_admin can only switch occupancy_mode for their unit")
		}
		if req.OccupancyMode == "" {
			return Unit{}, httpx.NewError(http.StatusBadRequest, "missing_occupancy_mode", "occupancy_mode is required")
		}
	}

	updated, err := s.repo.UpdateUnit(ctx, tenantID, actorID, unitID, req)
	if err != nil {
		return Unit{}, err
	}
	payload, _ := json.Marshal(req)
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit.updated", "unit", &unitID, payload, nil)
	return updated, nil
}

// DeleteUnit removes a unit (tenant owner/admin/super_admin only).
func (s *Service) DeleteUnit(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID) error {
	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		return httpx.NewError(http.StatusForbidden, "insufficient_role", "only tenant owner or admin can delete units")
	}
	if err := s.repo.DeleteUnit(ctx, tenantID, actorID, unitID); err != nil {
		return err
	}
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit.deleted", "unit", &unitID, json.RawMessage(`{}`), nil)
	return nil
}

// BulkUpsertUnits validates and (when dryRun is false) atomically upserts units.
func (s *Service) BulkUpsertUnits(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, req BulkUnitsRequest) (BulkUnitsResponse, error) {
	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "only tenant owner or admin can bulk create units")
	}
	dryRun := req.DryRun
	if req.DryRunSnake != nil {
		dryRun = *req.DryRunSnake
	}
	if len(req.Units) == 0 {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "empty_units", "at least one unit is required")
	}
	if len(req.Units) > 2000 {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "too_many_units", "maximum 2000 units per batch")
	}

	return s.processBulkUnits(ctx, tenantID, actorID, req.Units, dryRun)
}

func (s *Service) processBulkUnits(ctx context.Context, tenantID, actorID uuid.UUID, rawItems []BulkUnitItem, dryRun bool) (BulkUnitsResponse, error) {
	existingUnits, err := s.repo.ListUnits(ctx, tenantID, nil, nil, nil, nil, 5000, 0)
	if err != nil {
		return BulkUnitsResponse{}, err
	}
	existingCodes := make(map[string]bool, len(existingUnits))
	for _, u := range existingUnits {
		existingCodes[strings.ToUpper(u.UnitCode)] = true
	}

	seenInBatch := make(map[string]int, len(rawItems))
	validItems := make([]BulkUnitItem, 0, len(rawItems))
	preview := make([]BulkUnitPreviewItem, 0, len(rawItems))
	errs := make([]BulkUnitError, 0)

	for i, raw := range rawItems {
		rowNum := i + 1
		norm, valErr := normalizeBulkUnitItem(raw, rowNum)
		if valErr != nil {
			errs = append(errs, *valErr)
			preview = append(preview, BulkUnitPreviewItem{
				Row:           rowNum,
				Action:        "error",
				BlockTower:    raw.BlockTower,
				Floor:         raw.Floor,
				UnitCode:      raw.UnitCode,
				Name:          raw.Name,
				UnitType:      raw.UnitType,
				OccupancyMode: raw.OccupancyMode,
			})
			continue
		}
		if prevRow, dup := seenInBatch[norm.UnitCode]; dup {
			errs = append(errs, BulkUnitError{
				Row:      rowNum,
				UnitCode: norm.UnitCode,
				Field:    "unit_code",
				Message:  fmt.Sprintf("duplicate unit_code in batch (first seen at row %d)", prevRow),
			})
			preview = append(preview, BulkUnitPreviewItem{
				Row:           rowNum,
				Action:        "error",
				BlockTower:    norm.BlockTower,
				Floor:         norm.Floor,
				UnitCode:      norm.UnitCode,
				Name:          norm.Name,
				UnitType:      norm.UnitType,
				OccupancyMode: norm.OccupancyMode,
			})
			continue
		}
		seenInBatch[norm.UnitCode] = rowNum
		validItems = append(validItems, norm)

		action := "create"
		if existingCodes[norm.UnitCode] {
			action = "update"
		}
		preview = append(preview, BulkUnitPreviewItem{
			Row:           rowNum,
			Action:        action,
			BlockTower:    norm.BlockTower,
			Floor:         norm.Floor,
			UnitCode:      norm.UnitCode,
			Name:          norm.Name,
			UnitType:      norm.UnitType,
			OccupancyMode: norm.OccupancyMode,
		})
	}

	resp := BulkUnitsResponse{
		DryRun:     dryRun,
		Total:      len(rawItems),
		ValidCount: len(validItems),
		ErrorCount: len(errs),
		Preview:    preview,
		Errors:     errs,
	}

	if dryRun {
		return resp, nil
	}
	if len(errs) > 0 {
		return resp, httpx.NewError(http.StatusBadRequest, "validation_failed", "bulk unit import has validation errors", resp)
	}

	upserted, err := s.repo.BulkUpsertUnits(ctx, tenantID, actorID, validItems)
	if err != nil {
		return BulkUnitsResponse{}, err
	}
	resp.Upserted = len(upserted)
	resp.Units = upserted

	payload, _ := json.Marshal(map[string]any{"count": len(upserted)})
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit.bulk_upserted", "unit", nil, payload, nil)
	return resp, nil
}

// ImportUnitsFromReader parses a .xlsx or .csv file and performs dryRun validation or atomic upsert.
func (s *Service) ImportUnitsFromReader(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, filename string, r io.Reader, dryRun bool) (BulkUnitsResponse, error) {
	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "only tenant owner or admin can import units")
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	var rows [][]string
	switch ext {
	case ".csv":
		cr := csv.NewReader(r)
		cr.TrimLeadingSpace = true
		parsed, err := cr.ReadAll()
		if err != nil {
			return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_csv", "failed to parse CSV file: "+err.Error())
		}
		rows = parsed
	case ".xlsx":
		xf, err := excelize.OpenReader(r)
		if err != nil {
			return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_xlsx", "failed to open Excel workbook: "+err.Error())
		}
		defer func() { _ = xf.Close() }()
		sheet := xf.GetSheetName(0)
		if sheet == "" {
			return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "empty_workbook", "Excel workbook has no sheets")
		}
		parsed, err := xf.GetRows(sheet)
		if err != nil {
			return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_xlsx", "failed to read worksheet: "+err.Error())
		}
		rows = parsed
	default:
		return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "unsupported_file_type", "upload a .xlsx or .csv file")
	}

	if len(rows) < 2 {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "empty_import", "file must include a header row and at least one data row")
	}

	colIdx := make(map[string]int)
	for i, h := range rows[0] {
		key := strings.ToLower(strings.TrimSpace(h))
		if key != "" {
			colIdx[key] = i
		}
	}
	if _, ok := colIdx["unit_code"]; !ok {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "missing_header", "header row must contain unit_code column")
	}

	cell := func(row []string, key string) string {
		idx, ok := colIdx[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	items := make([]BulkUnitItem, 0, len(rows)-1)
	for _, row := range rows[1:] {
		nonEmpty := false
		for _, c := range row {
			if strings.TrimSpace(c) != "" {
				nonEmpty = true
				break
			}
		}
		if !nonEmpty {
			continue
		}
		items = append(items, BulkUnitItem{
			BlockTower:    cell(row, "block_tower"),
			Floor:         cell(row, "floor"),
			UnitCode:      cell(row, "unit_code"),
			Name:          cell(row, "name"),
			UnitType:      cell(row, "unit_type"),
			OccupancyMode: cell(row, "occupancy_mode"),
		})
	}
	if len(items) == 0 {
		return BulkUnitsResponse{}, httpx.NewError(http.StatusBadRequest, "empty_import", "no non-empty unit rows found")
	}
	return s.processBulkUnits(ctx, tenantID, actorID, items, dryRun)
}

// GenerateUnitsTemplate builds an importable .xlsx or .csv template.
func (s *Service) GenerateUnitsTemplate(format string) ([]byte, string, string, error) {
	headers := []string{"block_tower", "floor", "unit_code", "name", "unit_type", "occupancy_mode"}
	samples := [][]string{
		{"A", "1", "A-101", "Flat A-101", "flat", "owner"},
		{"A", "1", "A-102", "Flat A-102", "flat", "tenant"},
	}

	if strings.EqualFold(strings.TrimSpace(format), "csv") {
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write(headers)
		for _, row := range samples {
			_ = w.Write(row)
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return nil, "", "", err
		}
		return buf.Bytes(), "text/csv; charset=utf-8", "units-template.csv", nil
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetName(sheet, "Units")
	sheet = "Units"

	for col, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for rIdx, row := range samples {
		for cIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue(sheet, cell, val)
		}
	}
	_ = f.SetColWidth(sheet, "A", "F", 18)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, "", "", err
	}
	return buf.Bytes(), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "units-template.xlsx", nil
}

// ListUnitMemberships returns all memberships for a unit (for tenant admin/manager or unit members).
func (s *Service) ListUnitMemberships(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID) ([]UnitMembership, error) {
	if !isTenantAdminRole(actorRole, isSuperAdmin) && actorRole != "manager" {
		if _, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, actorID); err != nil {
			return nil, httpx.NewError(http.StatusForbidden, "insufficient_role", "access restricted to tenant admins or members of this unit")
		}
	}
	return s.repo.ListUnitMemberships(ctx, tenantID, unitID)
}

// ListUserUnitMemberships returns all active units the current user belongs to within the tenant.
func (s *Service) ListUserUnitMemberships(ctx context.Context, tenantID, userID uuid.UUID) ([]UnitMembership, error) {
	return s.repo.ListUserUnitMemberships(ctx, tenantID, userID)
}

// GetUnitMembership returns a specific user's membership on a unit.
func (s *Service) GetUnitMembership(ctx context.Context, tenantID, unitID, userID uuid.UUID) (UnitMembership, error) {
	return s.repo.GetUnitMembership(ctx, tenantID, unitID, userID)
}

// UpsertUnitMembership assigns or updates a unit membership enforcing role delegation rules.
func (s *Service) UpsertUnitMembership(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID uuid.UUID, req UpsertUnitMembershipRequest) (UnitMembership, error) {
	if !ValidUnitRoles[req.Role] {
		return UnitMembership{}, httpx.NewError(http.StatusBadRequest, "invalid_unit_role", "unsupported unit role: "+req.Role)
	}
	if _, err := s.repo.GetUnitByID(ctx, tenantID, unitID); err != nil {
		return UnitMembership{}, err
	}

	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		callerUM, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, actorID)
		if err != nil || !callerUM.IsActive {
			return UnitMembership{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "you do not have unit management privileges for this unit")
		}
		switch callerUM.Role {
		case "member_admin":
			if req.Role != "member" && req.Role != "tenant_admin" {
				return UnitMembership{}, httpx.NewError(http.StatusForbidden, "delegation_restricted", "member_admin can only assign member or tenant_admin roles")
			}
		case "tenant_admin":
			if req.Role != "tenant" {
				return UnitMembership{}, httpx.NewError(http.StatusForbidden, "delegation_restricted", "tenant_admin can only assign tenant role")
			}
		default:
			return UnitMembership{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "your unit role cannot manage unit memberships")
		}
	}

	var targetUser User
	var err error
	if req.UserID != nil {
		targetUser, err = s.repo.GetUserByID(ctx, *req.UserID)
		if err != nil {
			return UnitMembership{}, err
		}
	} else {
		targetUser, err = s.ResolveOrCreateGuest(ctx, req.UserName, req.UserMobile, req.UserEmail)
		if err != nil {
			return UnitMembership{}, err
		}
	}

	canApprove := true
	if req.CanApprove != nil {
		canApprove = *req.CanApprove
	}
	notifyEnabled := true
	if req.NotifyEnabled != nil {
		notifyEnabled = *req.NotifyEnabled
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var moveIn, moveOut *time.Time
	if s := cleanPtr(req.MoveInDate); s != nil {
		t, err := time.Parse("2006-01-02", *s)
		if err != nil {
			return UnitMembership{}, httpx.NewError(http.StatusBadRequest, "invalid_date", "move_in_date must be YYYY-MM-DD")
		}
		moveIn = &t
	}
	if s := cleanPtr(req.MoveOutDate); s != nil {
		t, err := time.Parse("2006-01-02", *s)
		if err != nil {
			return UnitMembership{}, httpx.NewError(http.StatusBadRequest, "invalid_date", "move_out_date must be YYYY-MM-DD")
		}
		moveOut = &t
	}

	um, err := s.repo.UpsertUnitMembership(ctx, tenantID, actorID, unitID, targetUser.UserID, req.Role, canApprove, notifyEnabled, isActive, moveIn, moveOut, req.Metadata, true)
	if err != nil {
		return UnitMembership{}, err
	}
	um.User = &targetUser

	payload, _ := json.Marshal(map[string]any{"unit_id": unitID, "target_user_id": targetUser.UserID, "role": req.Role})
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit_membership.upserted", "unit_membership", &um.UnitMembershipID, payload, nil)
	return um, nil
}

// DeleteUnitMembership removes a user from a unit while enforcing role delegation.
func (s *Service) DeleteUnitMembership(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitID, targetUserID uuid.UUID) error {
	targetUM, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, targetUserID)
	if err != nil {
		return err
	}
	if !isTenantAdminRole(actorRole, isSuperAdmin) {
		callerUM, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, actorID)
		if err != nil || !callerUM.IsActive {
			return httpx.NewError(http.StatusForbidden, "insufficient_role", "you do not have unit management privileges")
		}
		switch callerUM.Role {
		case "member_admin":
			if targetUM.Role != "member" && targetUM.Role != "tenant_admin" {
				return httpx.NewError(http.StatusForbidden, "delegation_restricted", "member_admin can only remove member or tenant_admin rows")
			}
		case "tenant_admin":
			if targetUM.Role != "tenant" {
				return httpx.NewError(http.StatusForbidden, "delegation_restricted", "tenant_admin can only remove tenant rows")
			}
		default:
			return httpx.NewError(http.StatusForbidden, "insufficient_role", "your unit role cannot remove unit memberships")
		}
	}
	if err := s.repo.DeleteUnitMembership(ctx, tenantID, actorID, unitID, targetUserID); err != nil {
		return err
	}
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorID, "core", "unit_membership.deleted", "unit_membership", &targetUM.UnitMembershipID, json.RawMessage(`{}`), nil)
	return nil
}

// ResolveUnitApprovalRecipients routes approval/arrival alerts strictly by unit occupancy_mode:
// - tenant: only active tenant_admin + tenant with can_approve=true and notify_enabled=true
// - owner:  only active member_admin + member with can_approve=true and notify_enabled=true
// - vacant: empty slice
func (s *Service) ResolveUnitApprovalRecipients(ctx context.Context, tenantID, unitID uuid.UUID) ([]UnitRecipient, error) {
	unit, err := s.repo.GetUnitByID(ctx, tenantID, unitID)
	if err != nil {
		return nil, err
	}
	switch unit.OccupancyMode {
	case "tenant":
		return s.repo.ResolveUnitApprovalRecipients(ctx, tenantID, unitID, []string{"tenant_admin", "tenant"})
	case "owner":
		return s.repo.ResolveUnitApprovalRecipients(ctx, tenantID, unitID, []string{"member_admin", "member"})
	case "vacant":
		return []UnitRecipient{}, nil
	default:
		return []UnitRecipient{}, nil
	}
}

// IsUserUnitApprover checks whether userID is currently authorized to approve/pre-approve for unitID
// taking the unit's occupancy_mode into account.
func (s *Service) IsUserUnitApprover(ctx context.Context, tenantID, unitID, userID uuid.UUID) (bool, error) {
	unit, err := s.repo.GetUnitByID(ctx, tenantID, unitID)
	if err != nil {
		return false, err
	}
	if !unit.IsActive || unit.OccupancyMode == "vacant" {
		return false, nil
	}
	um, err := s.repo.GetUnitMembership(ctx, tenantID, unitID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if !um.IsActive || !um.CanApprove {
		return false, nil
	}
	if unit.OccupancyMode == "tenant" {
		return um.Role == "tenant_admin" || um.Role == "tenant", nil
	}
	return um.Role == "member_admin" || um.Role == "member", nil
}

// UpsertPushSubscription registers or updates a Web Push subscription for the current user.
func (s *Service) UpsertPushSubscription(ctx context.Context, tenantID, userID uuid.UUID, req UpsertPushSubscriptionRequest) (PushSubscription, error) {
	req.Endpoint = strings.TrimSpace(req.Endpoint)
	req.P256dh = strings.TrimSpace(req.P256dh)
	req.AuthKey = strings.TrimSpace(req.AuthKey)
	if req.Endpoint == "" || req.P256dh == "" || req.AuthKey == "" {
		return PushSubscription{}, httpx.NewError(http.StatusBadRequest, "invalid_subscription", "endpoint, p256dh, and auth_key are required")
	}
	return s.repo.UpsertPushSubscription(ctx, tenantID, userID, req)
}

// DeletePushSubscription removes a Web Push subscription for the current user.
func (s *Service) DeletePushSubscription(ctx context.Context, tenantID, userID uuid.UUID, endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return httpx.NewError(http.StatusBadRequest, "invalid_endpoint", "endpoint is required")
	}
	return s.repo.DeletePushSubscriptionByEndpoint(ctx, tenantID, userID, endpoint)
}
