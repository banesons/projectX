package pos

import (
	"fmt"
	"strconv"
	"time"
)

// LineTaxResult holds exact integer paise GST breakdown for one line item.
type LineTaxResult struct {
	SubtotalPaise int64
	DiscountPaise int64
	TaxablePaise  int64
	CGSTPaise     int64
	SGSTPaise     int64
	IGSTPaise     int64
	TotalTaxPaise int64
	TotalPaise    int64
}

// ComputeLineTax calculates GST in integer paise using half-up rounding, never floats.
func ComputeLineTax(unitPricePaise int64, qty int32, discountPaise int64, taxRateBps int32, sellerState, placeOfSupply string) LineTaxResult {
	subtotal := unitPricePaise * int64(qty)
	if discountPaise < 0 {
		discountPaise = 0
	}
	if discountPaise > subtotal {
		discountPaise = subtotal
	}
	taxable := subtotal - discountPaise
	totalTax := (taxable*int64(taxRateBps) + 5000) / 10000

	var cgst, sgst, igst int64
	if placeOfSupply == "" || sellerState == "" || placeOfSupply == sellerState {
		cgst = totalTax / 2
		sgst = totalTax - cgst
	} else {
		igst = totalTax
	}

	return LineTaxResult{
		SubtotalPaise: subtotal,
		DiscountPaise: discountPaise,
		TaxablePaise:  taxable,
		CGSTPaise:     cgst,
		SGSTPaise:     sgst,
		IGSTPaise:     igst,
		TotalTaxPaise: totalTax,
		TotalPaise:    taxable + totalTax,
	}
}

// AllocateDiscounts distributes an order-level discount across line subtotals proportionally in integer paise.
func AllocateDiscounts(subtotals []int64, totalDiscount int64) []int64 {
	alloc := make([]int64, len(subtotals))
	if totalDiscount <= 0 || len(subtotals) == 0 {
		return alloc
	}
	var sum int64
	for _, s := range subtotals {
		sum += s
	}
	if sum <= 0 {
		return alloc
	}
	if totalDiscount >= sum {
		copy(alloc, subtotals)
		return alloc
	}

	var assigned int64
	for i, s := range subtotals {
		if i == len(subtotals)-1 {
			rem := totalDiscount - assigned
			if rem > s {
				rem = s
			}
			alloc[i] = rem
			break
		}
		share := (totalDiscount * s) / sum
		if share > s {
			share = s
		}
		alloc[i] = share
		assigned += share
	}
	return alloc
}

// ComputeRoundOffPaise returns the integer round-off to the nearest Rupee (100 paise).
func ComputeRoundOffPaise(grossPaise int64) int64 {
	rounded := ((grossPaise + 50) / 100) * 100
	return rounded - grossPaise
}

// FinancialYearCode returns the Indian FY string (Apr-Mar), e.g., "2026-27".
func FinancialYearCode(t time.Time) string {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err == nil {
		t = t.In(loc)
	}
	year := t.Year()
	if t.Month() < time.April {
		year--
	}
	return fmt.Sprintf("%04d-%02d", year, (year+1)%100)
}

// FormatInvoiceNumber produces a deterministic sequential document number.
func FormatInvoiceNumber(prefix, docType, fyCode string, seq int64) string {
	if docType == "credit_note" {
		return fmt.Sprintf("%s-CN/%s/%06d", prefix, fyCode, seq)
	}
	return fmt.Sprintf("%s/%s/%06d", prefix, fyCode, seq)
}

// FormatPaiseINR formats integer paise as an exact decimal rupee string without floating point arithmetic.
func FormatPaiseINR(p int64) string {
	sign := ""
	if p < 0 {
		sign = "-"
		p = -p
	}
	return fmt.Sprintf("%s%d.%02d", sign, p/100, p%100)
}

// FormatBPSPercent formats basis points (e.g. 500 -> "5", 250 -> "2.5") without floating point arithmetic.
func FormatBPSPercent(bps int32) string {
	whole := bps / 100
	frac := bps % 100
	if frac == 0 {
		return strconv.Itoa(int(whole))
	}
	if frac%10 == 0 {
		return fmt.Sprintf("%d.%d", whole, frac/10)
	}
	return fmt.Sprintf("%d.%02d", whole, frac)
}
