package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"bolobhai/internal/domain"

	"github.com/google/uuid"
)

var (
	ErrPhoneRequired = errors.New("phone required")
)

type BillingService struct {
	repo      domain.Repository
	secret    string
	publicURL string
}

func NewBillingService(repo domain.Repository) *BillingService {
	sec := strings.TrimSpace(os.Getenv("SESSION_SECRET"))
	if sec == "" {
		sec = "bolobhai-dev-secret-2026"
	}
	pub := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/")
	if pub == "" {
		pub = "http://localhost:3000"
	}
	return &BillingService{repo: repo, secret: sec, publicURL: pub}
}

func (b *BillingService) PublicSecret() string { return b.secret }

type AddLineInput struct {
	ItemID    string
	ItemName  string
	Quantity  string
	Unit      string
	RatePaise *int64
}

type AddLineOutput struct {
	Line             domain.DocumentLine   `json:"line"`
	Totals           domain.Totals         `json:"totals"`
	RateSource       string                `json:"rate_source"`
	NeedsRateConfirm bool                  `json:"needs_rate_confirm"`
	Warnings         []domain.StockWarning `json:"warnings"`
}

func (b *BillingService) AddLine(ctx context.Context, docID string, in AddLineInput) (AddLineOutput, error) {
	doc, err := b.repo.GetDocument(ctx, docID)
	if err != nil {
		return AddLineOutput{}, err
	}
	if doc.Status != "draft" {
		return AddLineOutput{}, domain.ErrValidationFailed
	}
	if domain.ParseQtyMilli(in.Quantity) <= 0 {
		return AddLineOutput{}, domain.ErrValidationFailed
	}

	var matchedItem *domain.Item
	if in.ItemID != "" {
		if it, err := b.repo.GetItem(ctx, in.ItemID); err == nil {
			matchedItem = &it
		}
	} else if strings.TrimSpace(in.ItemName) != "" {
		if matches, err := b.repo.MatchItem(ctx, in.ItemName, 1); err == nil && len(matches) > 0 && matches[0].Score >= 0.45 {
			if it, err := b.repo.GetItem(ctx, matches[0].ID); err == nil {
				matchedItem = &it
			}
		}
	}

	name := strings.TrimSpace(in.ItemName)
	unit := strings.TrimSpace(in.Unit)
	var itemID string
	var gstBps int32 = 1800
	var defaultRate int64
	if matchedItem != nil {
		itemID = matchedItem.ID
		name = matchedItem.Name
		if unit == "" {
			unit = matchedItem.Unit
		}
		gstBps = matchedItem.GSTRateBps
		defaultRate = matchedItem.DefaultRatePaise
	}
	if unit == "" {
		unit = "pcs"
	}

	// Rate rule (section 14.2)
	rateSource := "default"
	ratePaise := defaultRate
	needsConfirm := false
	if in.RatePaise != nil {
		ratePaise = *in.RatePaise
		rateSource = "spoken"
	} else if doc.PartyID != "" && itemID != "" {
		if lastRate, ok, _ := b.repo.GetLastCustomerRate(ctx, doc.PartyID, itemID); ok {
			ratePaise = lastRate
			rateSource = "last_sale"
			if lastRate != defaultRate {
				needsConfirm = true
			}
		}
	}

	line := domain.DocumentLine{
		ID:         uuid.NewString(),
		DocumentID: doc.ID,
		ItemID:     itemID,
		ItemName:   name,
		Quantity:   in.Quantity,
		Unit:       unit,
		RatePaise:  ratePaise,
		GSTRateBps: gstBps,
	}
	doc.Lines = append(doc.Lines, line)
	shop, _ := b.repo.GetShop(ctx)
	domain.ComputeDocumentTotals(&doc, shop.StateCode)
	updated, err := b.repo.UpdateDocument(ctx, doc)
	if err != nil {
		return AddLineOutput{}, err
	}

	warnings := []domain.StockWarning{}
	if matchedItem != nil {
		after := domain.ParseQtyMilli(matchedItem.StockQty) - domain.ParseQtyMilli(in.Quantity)
		if after <= domain.ParseQtyMilli(matchedItem.LowStockThreshold) {
			warnings = append(warnings, domain.StockWarning{
				Code: "low_stock", ItemID: matchedItem.ID, ItemName: matchedItem.Name, StockQty: matchedItem.StockQty,
			})
		}
	}
	addedLine := updated.Lines[len(updated.Lines)-1]
	return AddLineOutput{
		Line: addedLine, Totals: updated.Totals, RateSource: rateSource, NeedsRateConfirm: needsConfirm, Warnings: warnings,
	}, nil
}

func resolveLineIndex(lines []domain.DocumentLine, ref string) int {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1
	}
	if strings.EqualFold(ref, "last") {
		return len(lines) - 1
	}
	if pos, err := strconv.Atoi(ref); err == nil && pos >= 1 && pos <= len(lines) {
		return pos - 1
	}
	for i, l := range lines {
		if l.ID == ref {
			return i
		}
	}
	// Fuzzy match by item name (e.g., "chini" -> "Chini")
	bestIdx := -1
	bestScore := 0.0
	for i, l := range lines {
		if sc := domain.MatchScore(ref, l.ItemName); sc > bestScore {
			bestScore = sc
			bestIdx = i
		}
	}
	if bestScore >= 0.6 {
		return bestIdx
	}
	return -1
}

func (b *BillingService) UpdateLine(ctx context.Context, docID, ref string, qty, unit *string, ratePaise *int64) (domain.DocumentLine, domain.Totals, error) {
	doc, err := b.repo.GetDocument(ctx, docID)
	if err != nil {
		return domain.DocumentLine{}, domain.Totals{}, err
	}
	if doc.Status != "draft" {
		return domain.DocumentLine{}, domain.Totals{}, domain.ErrValidationFailed
	}
	idx := resolveLineIndex(doc.Lines, ref)
	if idx < 0 {
		return domain.DocumentLine{}, domain.Totals{}, domain.ErrNotFound
	}
	if qty != nil {
		if domain.ParseQtyMilli(*qty) <= 0 {
			return domain.DocumentLine{}, domain.Totals{}, domain.ErrValidationFailed
		}
		doc.Lines[idx].Quantity = *qty
	}
	if unit != nil && strings.TrimSpace(*unit) != "" {
		doc.Lines[idx].Unit = strings.TrimSpace(*unit)
	}
	if ratePaise != nil {
		if *ratePaise < 0 {
			return domain.DocumentLine{}, domain.Totals{}, domain.ErrValidationFailed
		}
		doc.Lines[idx].RatePaise = *ratePaise
	}
	shop, _ := b.repo.GetShop(ctx)
	domain.ComputeDocumentTotals(&doc, shop.StateCode)
	updated, err := b.repo.UpdateDocument(ctx, doc)
	if err != nil {
		return domain.DocumentLine{}, domain.Totals{}, err
	}
	return updated.Lines[idx], updated.Totals, nil
}

func (b *BillingService) RemoveLine(ctx context.Context, docID, ref string) (domain.Totals, error) {
	doc, err := b.repo.GetDocument(ctx, docID)
	if err != nil {
		return domain.Totals{}, err
	}
	if doc.Status != "draft" {
		return domain.Totals{}, domain.ErrValidationFailed
	}
	idx := resolveLineIndex(doc.Lines, ref)
	if idx < 0 {
		return domain.Totals{}, domain.ErrNotFound
	}
	doc.Lines = append(doc.Lines[:idx], doc.Lines[idx+1:]...)
	shop, _ := b.repo.GetShop(ctx)
	domain.ComputeDocumentTotals(&doc, shop.StateCode)
	updated, err := b.repo.UpdateDocument(ctx, doc)
	if err != nil {
		return domain.Totals{}, err
	}
	return updated.Totals, nil
}

func (b *BillingService) SetDiscount(ctx context.Context, docID, kind string, val int64) (domain.Totals, error) {
	doc, err := b.repo.GetDocument(ctx, docID)
	if err != nil {
		return domain.Totals{}, err
	}
	if doc.Status != "draft" {
		return domain.Totals{}, domain.ErrValidationFailed
	}
	switch kind {
	case "none":
		doc.DiscountType = "none"
		doc.DiscountValue = 0
	case "percent":
		if val < 0 || val > 10000 {
			return domain.Totals{}, domain.ErrValidationFailed
		}
		doc.DiscountType = "percent"
		doc.DiscountValue = val
	case "flat":
		if val < 0 {
			return domain.Totals{}, domain.ErrValidationFailed
		}
		doc.DiscountType = "flat"
		doc.DiscountValue = val
	default:
		return domain.Totals{}, domain.ErrValidationFailed
	}
	shop, _ := b.repo.GetShop(ctx)
	domain.ComputeDocumentTotals(&doc, shop.StateCode)
	updated, err := b.repo.UpdateDocument(ctx, doc)
	if err != nil {
		return domain.Totals{}, err
	}
	return updated.Totals, nil
}

type ShareWhatsAppResult struct {
	WhatsAppURL   string `json:"whatsapp_url"`
	Message       string `json:"message"`
	LinkExpiresAt string `json:"link_expires_at"`
}

func (b *BillingService) BuildWhatsAppShare(ctx context.Context, docID string) (ShareWhatsAppResult, error) {
	doc, err := b.repo.GetDocument(ctx, docID)
	if err != nil {
		return ShareWhatsAppResult{}, err
	}
	if doc.Party == nil || strings.TrimSpace(doc.Party.Phone) == "" {
		return ShareWhatsAppResult{}, ErrPhoneRequired
	}
	shop, _ := b.repo.GetShop(ctx)
	ttl := 7 * 24 * time.Hour
	exp := time.Now().UTC().Add(ttl)
	tok := SignPDFToken(b.secret, doc.ID, ttl)
	pdfURL := fmt.Sprintf("%s/api/v1/public/documents/%s", b.publicURL, tok)
	msg := fmt.Sprintf("Namaste %s ji, %s ki taraf se aapka bill %s (%s) ready hai. PDF link: %s",
		doc.Party.Name, shop.Name, doc.Number, domain.FormatINR(doc.Totals.TotalPaise), pdfURL)

	waURL := fmt.Sprintf("https://wa.me/%s?text=%s", cleanPhone(doc.Party.Phone), url.QueryEscape(msg))
	return ShareWhatsAppResult{
		WhatsAppURL:   waURL,
		Message:       msg,
		LinkExpiresAt: exp.Format(time.RFC3339),
	}, nil
}

type ReminderResult struct {
	Message     string `json:"message"`
	WhatsAppURL string `json:"whatsapp_url"`
}

func (b *BillingService) BuildPaymentReminder(ctx context.Context, partyID, tone string) (ReminderResult, error) {
	p, err := b.repo.GetParty(ctx, partyID)
	if err != nil {
		return ReminderResult{}, err
	}
	if strings.TrimSpace(p.Phone) == "" {
		return ReminderResult{}, ErrPhoneRequired
	}
	shop, _ := b.repo.GetShop(ctx)
	msg := fmt.Sprintf("Namaste %s ji, %s par aapka %s baaki hai. Kripya payment kar dein. Dhanyavaad!",
		p.Name, shop.Name, domain.FormatINR(p.BalancePaise))
	if tone == "polite" {
		msg = fmt.Sprintf("Namaste %s ji, aasha hai aap swasth honge. %s par aapka %s pending hai. Suvidha anusar bhej dein. Dhanyavaad!",
			p.Name, shop.Name, domain.FormatINR(p.BalancePaise))
	}
	_ = b.repo.MarkPartyReminded(ctx, p.ID)
	waURL := fmt.Sprintf("https://wa.me/%s?text=%s", cleanPhone(p.Phone), url.QueryEscape(msg))
	return ReminderResult{Message: msg, WhatsAppURL: waURL}, nil
}

func cleanPhone(ph string) string {
	var b strings.Builder
	for _, r := range ph {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) == 10 {
		return "91" + s
	}
	return s
}

