package service

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bolobhai/internal/domain"
)

type pdfTokenPayload struct {
	DocID string `json:"doc_id"`
	Exp   int64  `json:"exp"`
}

func SignPDFToken(secret, docID string, ttl time.Duration) string {
	p := pdfTokenPayload{DocID: docID, Exp: time.Now().UTC().Add(ttl).Unix()}
	b, _ := json.Marshal(p)
	data := base64.RawURLEncoding.EncodeToString(b)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return data + "." + sig
}

func VerifyPDFToken(secret, token string) (string, bool, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", false, fmt.Errorf("invalid token")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return "", false, fmt.Errorf("bad signature")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false, err
	}
	var p pdfTokenPayload
	if err := json.Unmarshal(b, &p); err != nil {
		return "", false, err
	}
	if time.Now().UTC().Unix() > p.Exp {
		return p.DocID, true, fmt.Errorf("expired")
	}
	return p.DocID, false, nil
}

func pdfEsc(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	return s
}

// GenerateInvoicePDF produces an A4 PDF 1.4 invoice styled after template_2_vintage.
func GenerateInvoicePDF(shop domain.Shop, doc domain.Document) []byte {
	var st bytes.Buffer

	drawRect := func(x, y, w, h float64) {
		st.WriteString(fmt.Sprintf("%.2f %.2f %.2f %.2f re S\n", x, y, w, h))
	}
	drawLine := func(x1, y1, x2, y2 float64) {
		st.WriteString(fmt.Sprintf("%.2f %.2f m %.2f %.2f l S\n", x1, y1, x2, y2))
	}
	drawText := func(font string, size, x, y float64, text string) {
		st.WriteString(fmt.Sprintf("BT /%s %.1f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x, y, pdfEsc(text)))
	}
	drawColorText := func(r, g, b float64, font string, size, x, y float64, text string) {
		st.WriteString(fmt.Sprintf("%.2f %.2f %.2f rg BT /%s %.1f Tf %.2f %.2f Td (%s) Tj ET 0 0 0 rg\n",
			r, g, b, font, size, x, y, pdfEsc(text)))
	}

	st.WriteString("0.6 w 0 0 0 RG 0 0 0 rg\n")

	// Title row above outer box
	drawColorText(0.12, 0.25, 0.69, "F2", 12, 260, 810, "TAX INVOICE")
	drawText("F1", 8, 455, 810, "ORIGINAL FOR RECIPIENT")

	// Outer frame: x=24..571 (w=547), y=45..800 (h=755)
	drawRect(24, 45, 547, 755)

	// Header box: y=710..800
	drawLine(24, 710, 571, 710)
	drawLine(300, 710, 300, 800) // vertical split: company vs invoice meta
	drawLine(435, 710, 435, 800) // invoice meta 2x2 split
	drawLine(300, 755, 571, 755)

	// Company details (left)
	drawText("F2", 11, 32, 782, strings.ToUpper(shop.Name))
	drawText("F1", 8.5, 32, 768, "GSTIN: "+shop.GSTIN)
	drawText("F1", 8.5, 32, 754, shop.Address)
	drawText("F1", 8.5, 32, 740, "Mobile: "+shop.Phone)

	// Invoice metadata (right 2x2)
	num := doc.Number
	if num == "" {
		num = "DRAFT"
	}
	pos := doc.PlaceOfSupply
	if pos == "" {
		pos = shop.StateCode
	}
	drawText("F1", 8, 308, 784, "Invoice #:")
	drawText("F2", 9.5, 308, 769, num)
	drawText("F1", 8, 443, 784, "Invoice Date:")
	drawText("F2", 9.5, 443, 769, doc.DocDate)
	drawText("F1", 8, 308, 739, "Place of Supply:")
	drawText("F2", 9.5, 308, 724, "State "+pos)
	drawText("F1", 8, 443, 739, "Status:")
	drawText("F2", 9.5, 443, 724, strings.ToUpper(doc.Status))

	// Customer Details box: y=650..710
	drawLine(24, 650, 571, 650)
	partyName := "Walk-in Customer"
	partyPhone := ""
	if doc.Party != nil {
		partyName = doc.Party.Name
		partyPhone = doc.Party.Phone
	}
	drawText("F1", 8, 32, 694, "Customer Details:")
	drawText("F2", 10, 32, 678, partyName)
	if partyPhone != "" {
		drawText("F1", 8.5, 32, 662, "Ph: "+partyPhone)
	}

	// Items table header: y=628..650
	drawLine(24, 628, 571, 628)
	cols := []float64{48, 250, 320, 375, 445, 505}
	for _, cx := range cols {
		drawLine(cx, 250, cx, 650)
	}
	drawText("F2", 8.5, 32, 636, "#")
	drawText("F2", 8.5, 56, 636, "Item")
	drawText("F2", 8.5, 258, 636, "Rate/Item")
	drawText("F2", 8.5, 330, 636, "Qty")
	drawText("F2", 8.5, 382, 636, "Taxable")
	drawText("F2", 8.5, 455, 636, "Tax")
	drawText("F2", 8.5, 515, 636, "Amount")

	// Items rows starting at y=610
	y := 612.0
	for _, l := range doc.Lines {
		if y < 265 {
			break
		}
		name := l.ItemName
		if len(name) > 32 {
			name = name[:32]
		}
		tax := l.CGSTPaise + l.SGSTPaise + l.IGSTPaise
		lineTotal := l.TaxablePaise + tax
		drawText("F1", 8.5, 32, y, fmt.Sprintf("%d", l.Position))
		drawText("F2", 8.5, 56, y, name)
		drawText("F1", 8.5, 258, y, formatRsPlain(l.RatePaise))
		drawText("F1", 8.5, 328, y, strings.TrimSuffix(l.Quantity, ".000")+" "+l.Unit)
		drawText("F1", 8.5, 384, y, formatRsPlain(l.TaxablePaise))
		drawText("F1", 8.5, 453, y, formatRsPlain(tax))
		drawText("F2", 8.5, 515, y, formatRsPlain(lineTotal))
		y -= 18
	}

	// Totals band: y=170..250
	drawLine(24, 250, 571, 250)
	drawLine(24, 170, 571, 170)
	drawText("F1", 8.5, 32, 232, fmt.Sprintf("Total Items: %d", len(doc.Lines)))
	drawText("F1", 8.5, 375, 234, "Taxable Amount")
	drawText("F2", 9, 495, 234, "Rs "+formatRsPlain(doc.Totals.TaxablePaise))

	if doc.Totals.IGSTPaise > 0 {
		drawText("F1", 8.5, 375, 218, "IGST")
		drawText("F1", 8.5, 495, 218, "Rs "+formatRsPlain(doc.Totals.IGSTPaise))
	} else {
		drawText("F1", 8.5, 375, 218, "CGST + SGST")
		drawText("F1", 8.5, 495, 218, "Rs "+formatRsPlain(doc.Totals.CGSTPaise+doc.Totals.SGSTPaise))
	}

	drawText("F1", 8.5, 375, 202, "Round-off")
	drawText("F1", 8.5, 495, 202, "Rs "+formatRsPlain(doc.Totals.RoundOffPaise))

	drawLine(365, 194, 571, 194)
	drawText("F2", 11, 375, 178, "Total")
	drawText("F2", 11, 490, 178, "Rs "+formatRsPlain(doc.Totals.TotalPaise))

	// Payment summary: y=140..170
	drawLine(24, 140, 571, 140)
	drawText("F1", 8.5, 32, 152, fmt.Sprintf("Paid: Rs %s    |    Balance Due: Rs %s",
		formatRsPlain(doc.Totals.PaidPaise), formatRsPlain(doc.Totals.BalanceDuePaise)))

	// Footer: Notes & Authorised Signatory y=45..140
	drawLine(300, 45, 300, 140)
	drawText("F2", 8.5, 32, 122, "Notes:")
	drawText("F1", 8.5, 32, 108, "Thank you for the Business!")
	drawText("F1", 8.5, 420, 122, "For "+shop.Name)
	drawText("F2", 8.5, 435, 58, "Authorised Signatory")

	// Bottom caption
	drawText("F1", 7.5, 24, 30, "Page 1 / 1   This is a digitally generated document.   Powered by BoloBhai")

	streamBytes := st.Bytes()
	var pdf bytes.Buffer
	var offsets []int

	writeObj := func(id int, body string) {
		offsets = append(offsets, pdf.Len())
		pdf.WriteString(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", id, body))
	}

	pdf.WriteString("%PDF-1.4\n")
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> >> >>")
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(streamBytes), string(streamBytes)))
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObj(6, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")

	xrefPos := pdf.Len()
	pdf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1))
	for _, off := range offsets {
		pdf.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	pdf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefPos))
	return pdf.Bytes()
}

func formatRsPlain(paise int64) string {
	neg := paise < 0
	if neg {
		paise = -paise
	}
	s := fmt.Sprintf("%d.%02d", paise/100, paise%100)
	if neg {
		return "-" + s
	}
	return s
}
