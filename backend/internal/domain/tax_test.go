package domain

import "testing"

func TestComputeDocumentTotals_RequiredFixtures(t *testing.T) {
	// Fixture 1: 2 x Rs 450 at 18% intra-state -> taxable 90000, CGST 8100, SGST 8100, total 106200
	doc1 := &Document{
		PlaceOfSupply: "03",
		Lines: []DocumentLine{
			{Quantity: "2.000", RatePaise: 45000, GSTRateBps: 1800},
		},
	}
	ComputeDocumentTotals(doc1, "03")
	if doc1.Totals.TaxablePaise != 90000 || doc1.Totals.CGSTPaise != 8100 || doc1.Totals.SGSTPaise != 8100 || doc1.Totals.TotalPaise != 106200 {
		t.Fatalf("fixture 1 mismatch: %+v", doc1.Totals)
	}

	// Fixture 2: 1 x Rs 99.50 at 5% -> taxable 9950, tax 498 (249+249), round-off -48, payable 10400
	doc2 := &Document{
		PlaceOfSupply: "03",
		Lines: []DocumentLine{
			{Quantity: "1.000", RatePaise: 9950, GSTRateBps: 500},
		},
	}
	ComputeDocumentTotals(doc2, "03")
	if doc2.Totals.TaxablePaise != 9950 || doc2.Totals.CGSTPaise != 249 || doc2.Totals.SGSTPaise != 249 || doc2.Totals.RoundOffPaise != -48 || doc2.Totals.TotalPaise != 10400 {
		t.Fatalf("fixture 2 mismatch: %+v", doc2.Totals)
	}
}

func TestFormatINR(t *testing.T) {
	if got := FormatINR(10620000); got != "₹1,06,200" {
		t.Fatalf("expected ₹1,06,200, got %s", got)
	}
	if got := FormatINR(45000); got != "₹450" {
		t.Fatalf("expected ₹450, got %s", got)
	}
}

