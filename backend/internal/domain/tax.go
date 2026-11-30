package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ParseQtyMilli parses a decimal quantity string (e.g., "2.000", "1.5") into milli-units (int64).
func ParseQtyMilli(q string) int64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(q), 64)
	if err != nil || f < 0 {
		return 0
	}
	return int64(math.Round(f * 1000.0))
}

// ComputeDocumentTotals calculates all line taxes and invoice totals in integer paise.
// Implements section 14.3:
// - Line taxable = round(qty * rate_paise)
// - Tax = (taxable * rate_bps + 5000) / 10000
// - Intra-state (or unknown): CGST = floor(tax / 2), SGST = tax - CGST
// - Inter-state: IGST = tax
// - Round-off to nearest rupee (100 paise)
func ComputeDocumentTotals(doc *Document, shopStateCode string) {
	var subtotal int64
	for i := range doc.Lines {
		l := &doc.Lines[i]
		l.Position = i + 1
		qtyMilli := ParseQtyMilli(l.Quantity)
		// (qtyMilli * ratePaise + 500) / 1000
		lineAmount := (qtyMilli*l.RatePaise + 500) / 1000
		l.TaxablePaise = lineAmount
		l.AmountPaise = lineAmount
		subtotal += lineAmount
	}

	var discountPaise int64
	switch doc.DiscountType {
	case "percent":
		discountPaise = (subtotal*doc.DiscountValue + 5000) / 10000
	case "flat":
		discountPaise = doc.DiscountValue
	}
	if discountPaise > subtotal {
		discountPaise = subtotal
	}

	interState := doc.PlaceOfSupply != "" && shopStateCode != "" && doc.PlaceOfSupply != shopStateCode

	var totalTaxable, totalCGST, totalSGST, totalIGST int64
	var allocatedDiscount int64

	for i := range doc.Lines {
		l := &doc.Lines[i]
		var lineDisc int64
		if subtotal > 0 && discountPaise > 0 {
			if i == len(doc.Lines)-1 {
				lineDisc = discountPaise - allocatedDiscount
			} else {
				lineDisc = (l.TaxablePaise * discountPaise) / subtotal
				allocatedDiscount += lineDisc
			}
		}
		taxable := l.TaxablePaise - lineDisc
		if taxable < 0 {
			taxable = 0
		}
		l.TaxablePaise = taxable

		tax := (taxable*int64(l.GSTRateBps) + 5000) / 10000
		if interState {
			l.IGSTPaise = tax
			l.CGSTPaise = 0
			l.SGSTPaise = 0
		} else {
			l.CGSTPaise = tax / 2
			l.SGSTPaise = tax - l.CGSTPaise
			l.IGSTPaise = 0
		}
		totalTaxable += taxable
		totalCGST += l.CGSTPaise
		totalSGST += l.SGSTPaise
		totalIGST += l.IGSTPaise
	}

	rawTotal := totalTaxable + totalCGST + totalSGST + totalIGST
	// Round to nearest rupee (100 paise)
	roundedTotal := ((rawTotal + 50) / 100) * 100
	roundOff := roundedTotal - rawTotal

	paid := doc.Totals.PaidPaise
	due := roundedTotal - paid
	if due < 0 {
		due = 0
	}

	doc.Totals = Totals{
		SubtotalPaise:   subtotal,
		DiscountPaise:   discountPaise,
		TaxablePaise:    totalTaxable,
		CGSTPaise:       totalCGST,
		SGSTPaise:       totalSGST,
		IGSTPaise:       totalIGST,
		RoundOffPaise:   roundOff,
		TotalPaise:      roundedTotal,
		PaidPaise:       paid,
		BalanceDuePaise: due,
	}
}

// FormatINR formats integer paise into Indian Rupee grouping (e.g. 10620000 -> "₹1,06,200.00").
func FormatINR(paise int64) string {
	neg := paise < 0
	if neg {
		paise = -paise
	}
	rupees := paise / 100
	rem := paise % 100

	s := strconv.FormatInt(rupees, 10)
	if len(s) > 3 {
		last3 := s[len(s)-3:]
		rest := s[:len(s)-3]
		var parts []string
		for len(rest) > 2 {
			parts = append([]string{rest[len(rest)-2:]}, parts...)
			rest = rest[:len(rest)-2]
		}
		if rest != "" {
			parts = append([]string{rest}, parts...)
		}
		s = strings.Join(parts, ",") + "," + last3
	}

	prefix := "₹"
	if neg {
		prefix = "-₹"
	}
	if rem == 0 {
		return fmt.Sprintf("%s%s", prefix, s)
	}
	return fmt.Sprintf("%s%s.%02d", prefix, s, rem)
}

