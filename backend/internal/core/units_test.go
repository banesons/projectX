package core_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"projectx/backend/internal/core"
)

func TestGenerateAndImportUnitsXLSX(t *testing.T) {
	repo := newMemCoreRepo()
	svc := core.NewService(repo)

	xlsxBytes, ct, fname, err := svc.GenerateUnitsTemplate("xlsx")
	if err != nil {
		t.Fatalf("generate xlsx template: %v", err)
	}
	if !strings.Contains(ct, "spreadsheetml") || fname != "units-template.xlsx" {
		t.Fatalf("unexpected template metadata: %s %s", ct, fname)
	}

	// Verify template is valid Excel and test row-level validation errors on invalid workbook
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "block_tower")
	_ = f.SetCellValue(sheet, "B1", "floor")
	_ = f.SetCellValue(sheet, "C1", "unit_code")
	_ = f.SetCellValue(sheet, "D1", "name")
	_ = f.SetCellValue(sheet, "E1", "unit_type")
	_ = f.SetCellValue(sheet, "F1", "occupancy_mode")

	_ = f.SetCellValue(sheet, "A2", "A")
	_ = f.SetCellValue(sheet, "B2", "1")
	_ = f.SetCellValue(sheet, "C2", "A-101")
	_ = f.SetCellValue(sheet, "D2", "Flat A-101")
	_ = f.SetCellValue(sheet, "E2", "flat")
	_ = f.SetCellValue(sheet, "F2", "owner")

	_ = f.SetCellValue(sheet, "A3", "A")
	_ = f.SetCellValue(sheet, "B3", "1")
	_ = f.SetCellValue(sheet, "C3", "A-102")
	_ = f.SetCellValue(sheet, "D3", "Bad Mode")
	_ = f.SetCellValue(sheet, "E3", "flat")
	_ = f.SetCellValue(sheet, "F3", "invalid_mode")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}

	res, err := svc.ImportUnitsFromReader(context.Background(), uuid.New(), uuid.New(), "owner", false, "units.xlsx", bytes.NewReader(buf.Bytes()), true)
	if err != nil {
		t.Fatalf("dryRun xlsx import: %v", err)
	}
	if !res.DryRun || res.Total != 2 || res.ValidCount != 1 || res.ErrorCount != 1 {
		t.Fatalf("expected 1 valid and 1 error in dryRun, got %+v", res)
	}
	if res.Errors[0].Row != 2 || res.Errors[0].Field != "occupancy_mode" {
		t.Fatalf("unexpected row error: %+v", res.Errors[0])
	}
	if len(xlsxBytes) == 0 {
		t.Fatalf("expected non-empty template bytes")
	}
}
