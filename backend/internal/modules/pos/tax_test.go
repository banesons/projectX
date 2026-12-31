package pos_test

import (
	"testing"
	"time"

	"projectx/backend/internal/modules/pos"
)

func TestComputeLineTaxIntegerPaise(t *testing.T) {
	// Odd tax amount: 10100 paise * 5% (500 bps) = 505 paise -> CGST 252 + SGST 253 = 505
	res := pos.ComputeLineTax(10100, 1, 0, 500, "27", "27")
	if res.TaxablePaise != 10100 || res.TotalTaxPaise != 505 || res.CGSTPaise != 252 || res.SGSTPaise != 253 || res.IGSTPaise != 0 {
		t.Fatalf("unexpected intra-state GST breakdown: %+v", res)
	}
	if res.TotalPaise != 10605 {
		t.Fatalf("expected total 10605, got %d", res.TotalPaise)
	}

	// Inter-state IGST
	igst := pos.ComputeLineTax(34000, 2, 8000, 500, "27", "29")
	if igst.TaxablePaise != 60000 || igst.IGSTPaise != 3000 || igst.CGSTPaise != 0 || igst.SGSTPaise != 0 || igst.TotalPaise != 63000 {
		t.Fatalf("unexpected inter-state IGST breakdown: %+v", igst)
	}
}

func TestAllocateDiscountsPreservesExactSum(t *testing.T) {
	alloc := pos.AllocateDiscounts([]int64{33300, 33300, 33400}, 1000)
	var sum int64
	for _, a := range alloc {
		sum += a
	}
	if sum != 1000 {
		t.Fatalf("expected discount sum 1000, got %d (%v)", sum, alloc)
	}
}

func TestFinancialYearCode(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	dec := time.Date(2026, time.December, 25, 10, 0, 0, 0, ist)
	if got := pos.FinancialYearCode(dec); got != "2026-27" {
		t.Fatalf("expected 2026-27 for Dec 2026, got %s", got)
	}
	feb := time.Date(2027, time.February, 10, 10, 0, 0, 0, ist)
	if got := pos.FinancialYearCode(feb); got != "2026-27" {
		t.Fatalf("expected 2026-27 for Feb 2027, got %s", got)
	}
	apr := time.Date(2027, time.April, 1, 10, 0, 0, 0, ist)
	if got := pos.FinancialYearCode(apr); got != "2027-28" {
		t.Fatalf("expected 2027-28 for Apr 2027, got %s", got)
	}
}

func TestFormatPaiseINRAndBPS(t *testing.T) {
	cases := []struct {
		paise int64
		want  string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{18000, "180.00"},
		{12345, "123.45"},
		{-29400, "-294.00"},
		{-5, "-0.05"},
	}
	for _, tc := range cases {
		if got := pos.FormatPaiseINR(tc.paise); got != tc.want {
			t.Fatalf("FormatPaiseINR(%d) = %q, want %q", tc.paise, got, tc.want)
		}
	}
	if got := pos.FormatBPSPercent(500); got != "5" {
		t.Fatalf("expected 5, got %s", got)
	}
	if got := pos.FormatBPSPercent(250); got != "2.5" {
		t.Fatalf("expected 2.5, got %s", got)
	}
	if got := pos.FormatBPSPercent(125); got != "1.25" {
		t.Fatalf("expected 1.25, got %s", got)
	}
}
