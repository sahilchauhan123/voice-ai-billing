package repository

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"bolobhai/internal/domain"

	"github.com/google/uuid"
)

type MemoryRepo struct {
	mu          sync.RWMutex
	shop        domain.Shop
	settings    domain.Settings
	parties     map[string]domain.Party
	items       map[string]domain.Item
	documents   map[string]domain.Document
	payments    map[string]domain.Payment
	allocations map[string][]domain.PaymentAllocation
	sessions    map[string]*domain.VoiceSession
	turns       map[string][]domain.VoiceTurnLog
	idempotency map[string]idemEntry
	confirmToks map[string]confirmToken
	invoiceSeq  int
}

type idemEntry struct {
	status    int
	body      []byte
	reqHash   string
	createdAt time.Time
}

type confirmToken struct {
	Action      string
	TargetID    string
	PayloadHash string
	ExpiresAt   time.Time
	Used        bool
}

func NewMemoryRepo() *MemoryRepo {
	shop := domain.Shop{
		ID:        DefaultShopID,
		Name:      "BoloBhai Voice Billing",
		GSTIN:     "03AABCG1234F1Z5",
		StateCode: "03",
		Address:   "Main Market, Ludhiana, Punjab",
		Phone:     "9876500001",
	}
	r := &MemoryRepo{
		shop:        shop,
		settings:    DefaultSettings(shop),
		parties:     make(map[string]domain.Party),
		items:       make(map[string]domain.Item),
		documents:   make(map[string]domain.Document),
		payments:    make(map[string]domain.Payment),
		allocations: make(map[string][]domain.PaymentAllocation),
		sessions:    make(map[string]*domain.VoiceSession),
		turns:       make(map[string][]domain.VoiceTurnLog),
		idempotency: make(map[string]idemEntry),
		confirmToks: make(map[string]confirmToken),
		invoiceSeq:  1,
	}
	for _, p := range SeedParties(shop.ID) {
		r.parties[p.ID] = p
	}
	for _, it := range SeedItems(shop.ID) {
		r.items[it.ID] = it
	}
	return r
}

func (r *MemoryRepo) BackendKind() string { return "memory" }

func (r *MemoryRepo) GetShop(_ context.Context) (domain.Shop, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.shop, nil
}

func (r *MemoryRepo) GetSettings(_ context.Context) (domain.Settings, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.settings, nil
}

func (r *MemoryRepo) UpdateSettings(_ context.Context, patch map[string]interface{}) (domain.Settings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	curBytes, _ := json.Marshal(r.settings)
	var merged map[string]interface{}
	_ = json.Unmarshal(curBytes, &merged)
	deepMerge(merged, patch)
	nextBytes, _ := json.Marshal(merged)
	var next domain.Settings
	if err := json.Unmarshal(nextBytes, &next); err != nil {
		return r.settings, domain.ErrValidationFailed
	}
	next.Document.PricesIncludeTax = false
	r.settings = next
	r.shop.Name = next.Company.Name
	r.shop.GSTIN = next.Company.GSTIN
	r.shop.StateCode = next.Company.StateCode
	r.shop.Address = next.Company.Address
	r.shop.Phone = next.Company.Phone
	return r.settings, nil
}

func (r *MemoryRepo) GetHomeSummary(_ context.Context) (domain.HomeSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	today, _ := PeriodRange("today", "", "")
	out := domain.HomeSummary{RecentInvoices: []domain.RecentInvoice{}}

	for _, p := range r.parties {
		out.OutstandingTotalPaise += p.BalancePaise
	}
	var saved []domain.Document
	for _, d := range r.documents {
		if d.Status == "saved" {
			saved = append(saved, d)
			if d.DocDate == today {
				out.TodaySalePaise += d.Totals.TotalPaise
				out.InvoicesToday++
			}
		}
	}
	sort.Slice(saved, func(i, j int) bool { return saved[i].CreatedAt.After(saved[j].CreatedAt) })
	for i, d := range saved {
		if i >= 5 {
			break
		}
		pName := "Walk-in"
		if d.Party != nil {
			pName = d.Party.Name
		}
		out.RecentInvoices = append(out.RecentInvoices, domain.RecentInvoice{
			ID: d.ID, Number: d.Number, PartyName: pName, TotalPaise: d.Totals.TotalPaise, Status: d.Status,
		})
	}
	for _, it := range r.items {
		if domain.ParseQtyMilli(it.StockQty) <= domain.ParseQtyMilli(it.LowStockThreshold) {
			out.LowStockCount++
		}
	}
	return out, nil
}

func (r *MemoryRepo) GetSTTPromptContext(_ context.Context) (domain.STTPromptContext, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out domain.STTPromptContext
	for _, p := range r.parties {
		out.CustomerNames = append(out.CustomerNames, p.Name)
	}
	for _, it := range r.items {
		out.ItemNames = append(out.ItemNames, it.Name)
	}
	return out, nil
}

func (r *MemoryRepo) CreateParty(_ context.Context, p domain.Party) (domain.Party, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.ShopID = r.shop.ID
	r.parties[p.ID] = p
	return p, nil
}

func (r *MemoryRepo) ListParties(_ context.Context, f domain.PartyFilter) ([]domain.Party, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(f.Search))
	var list []domain.Party
	for _, p := range r.parties {
		if f.HasBalance && p.BalancePaise <= 0 {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(p.Phone, q) {
			list = append(list, p)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return paginateParties(list, f.Page, f.PerPage), len(list), nil
}

func paginateParties(list []domain.Party, page, perPage int) []domain.Party {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	start := (page - 1) * perPage
	if start >= len(list) {
		return []domain.Party{}
	}
	end := start + perPage
	if end > len(list) {
		end = len(list)
	}
	return list[start:end]
}

func (r *MemoryRepo) GetParty(_ context.Context, id string) (domain.Party, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.parties[id]
	if !ok {
		return p, domain.ErrNotFound
	}
	return p, nil
}

func (r *MemoryRepo) UpdateParty(_ context.Context, id string, patch map[string]interface{}) (domain.Party, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.parties[id]
	if !ok {
		return p, domain.ErrNotFound
	}
	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		p.Name = strings.TrimSpace(v)
	}
	if v, ok := patch["phone"].(string); ok {
		p.Phone = strings.TrimSpace(v)
	}
	if v, ok := patch["gstin"].(string); ok {
		p.GSTIN = strings.TrimSpace(v)
	}
	if v, ok := patch["state_code"].(string); ok {
		p.StateCode = strings.TrimSpace(v)
	}
	if v, ok := patch["address"].(string); ok {
		p.Address = strings.TrimSpace(v)
	}
	r.parties[id] = p
	return p, nil
}

func (r *MemoryRepo) GetPartyLedger(_ context.Context, id string, dateFrom, dateTo string, page, perPage int) ([]domain.LedgerEntry, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, ok := r.parties[id]; !ok {
		return nil, 0, domain.ErrNotFound
	}
	var entries []domain.LedgerEntry
	for _, d := range r.documents {
		if d.PartyID == id && (d.Status == "saved" || d.Status == "cancelled") {
			if (dateFrom != "" && d.DocDate < dateFrom) || (dateTo != "" && d.DocDate > dateTo) {
				continue
			}
			entries = append(entries, domain.LedgerEntry{Date: d.DocDate, Type: "invoice", Ref: d.Number, DebitPaise: d.Totals.TotalPaise})
			if d.Status == "cancelled" {
				entries = append(entries, domain.LedgerEntry{Date: d.DocDate, Type: "cancel", Ref: d.Number, CreditPaise: d.Totals.TotalPaise})
			}
		}
	}
	for _, p := range r.payments {
		if p.PartyID == id && !p.Voided {
			if (dateFrom != "" && p.PaymentDate < dateFrom) || (dateTo != "" && p.PaymentDate > dateTo) {
				continue
			}
			entries = append(entries, domain.LedgerEntry{Date: p.PaymentDate, Type: "payment", Ref: strings.ToUpper(p.Mode), CreditPaise: p.AmountPaise})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Date < entries[j].Date })
	var running int64
	for i := range entries {
		running += entries[i].DebitPaise - entries[i].CreditPaise
		entries[i].BalancePaise = running
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	start := (page - 1) * perPage
	if start >= len(entries) {
		return []domain.LedgerEntry{}, len(entries), nil
	}
	end := start + perPage
	if end > len(entries) {
		end = len(entries)
	}
	return entries[start:end], len(entries), nil
}

func (r *MemoryRepo) MatchParty(_ context.Context, query string, limit int) ([]domain.PartyMatch, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 5
	}
	var out []domain.PartyMatch
	for _, p := range r.parties {
		sc := domain.MatchScore(query, p.Name)
		if sc >= 0.35 {
			out = append(out, domain.PartyMatch{ID: p.ID, Name: p.Name, Score: sc, Phone: p.Phone, BalancePaise: p.BalancePaise})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []domain.PartyMatch{}
	}
	return out, nil
}

func (r *MemoryRepo) MarkPartyReminded(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.parties[id]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC().Format(time.RFC3339)
	p.LastRemindedAt = &now
	r.parties[id] = p
	return nil
}

func (r *MemoryRepo) CreateItem(_ context.Context, it domain.Item, aliases []string) (domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if it.ID == "" {
		it.ID = uuid.NewString()
	}
	it.ShopID = r.shop.ID
	if it.StockQty == "" {
		it.StockQty = "0.000"
	}
	if it.LowStockThreshold == "" {
		it.LowStockThreshold = "5.000"
	}
	for _, a := range aliases {
		a = strings.TrimSpace(a)
		if a != "" {
			it.Aliases = append(it.Aliases, domain.ItemAlias{ID: uuid.NewString(), ItemID: it.ID, Alias: a})
		}
	}
	r.items[it.ID] = it
	return it, nil
}

func (r *MemoryRepo) ListItems(_ context.Context, f domain.ItemFilter) ([]domain.Item, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(f.Search))
	var list []domain.Item
	for _, it := range r.items {
		if f.LowStock && domain.ParseQtyMilli(it.StockQty) > domain.ParseQtyMilli(it.LowStockThreshold) {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(it.Name), q) {
			list = append(list, it)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	start := (f.Page - 1) * f.PerPage
	if start >= len(list) {
		return []domain.Item{}, len(list), nil
	}
	end := start + f.PerPage
	if end > len(list) {
		end = len(list)
	}
	return list[start:end], len(list), nil
}

func (r *MemoryRepo) GetItem(_ context.Context, id string) (domain.Item, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	it, ok := r.items[id]
	if !ok {
		return it, domain.ErrNotFound
	}
	return it, nil
}

func (r *MemoryRepo) UpdateItem(_ context.Context, id string, patch map[string]interface{}) (domain.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.items[id]
	if !ok {
		return it, domain.ErrNotFound
	}
	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		it.Name = strings.TrimSpace(v)
	}
	if v, ok := patch["unit"].(string); ok && strings.TrimSpace(v) != "" {
		it.Unit = strings.TrimSpace(v)
	}
	if v, ok := patch["hsn_sac"].(string); ok {
		it.HSNSAC = strings.TrimSpace(v)
	}
	if v, ok := patch["low_stock_threshold"].(string); ok && v != "" {
		it.LowStockThreshold = v
	}
	if v, ok := patch["default_rate_paise"].(float64); ok {
		it.DefaultRatePaise = int64(v)
	}
	if v, ok := patch["gst_rate_bps"].(float64); ok {
		it.GSTRateBps = int32(v)
	}
	r.items[id] = it
	return it, nil
}

func (r *MemoryRepo) MatchItem(_ context.Context, query string, limit int) ([]domain.ItemMatch, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 5
	}
	var out []domain.ItemMatch
	for _, it := range r.items {
		best := domain.MatchScore(query, it.Name)
		for _, al := range it.Aliases {
			if sc := domain.MatchScore(query, al.Alias); sc > best {
				best = sc
			}
		}
		if best >= 0.35 {
			out = append(out, domain.ItemMatch{
				ID: it.ID, Name: it.Name, Score: best, Unit: it.Unit,
				RatePaise: it.DefaultRatePaise, StockQty: it.StockQty, GSTRateBps: it.GSTRateBps,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []domain.ItemMatch{}
	}
	return out, nil
}

func (r *MemoryRepo) AddItemAlias(_ context.Context, itemID, alias string) (domain.ItemAlias, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.items[itemID]
	if !ok {
		return domain.ItemAlias{}, domain.ErrNotFound
	}
	al := domain.ItemAlias{ID: uuid.NewString(), ItemID: itemID, Alias: strings.TrimSpace(alias)}
	it.Aliases = append(it.Aliases, al)
	r.items[itemID] = it
	return al, nil
}

func (r *MemoryRepo) DeleteItemAlias(_ context.Context, itemID, aliasID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.items[itemID]
	if !ok {
		return domain.ErrNotFound
	}
	for i, al := range it.Aliases {
		if al.ID == aliasID {
			it.Aliases = append(it.Aliases[:i], it.Aliases[i+1:]...)
			r.items[itemID] = it
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *MemoryRepo) AdjustStock(_ context.Context, itemID, delta, reason, notes string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.items[itemID]
	if !ok {
		return "", domain.ErrNotFound
	}
	deltaMilli, err := ParseDecimalMilliSigned(delta)
	if err != nil {
		return "", domain.ErrValidationFailed
	}
	curMilli, _ := ParseDecimalMilliSigned(it.StockQty)
	it.StockQty = FormatQty(curMilli + deltaMilli)
	r.items[itemID] = it
	return it.StockQty, nil
}

func (r *MemoryRepo) GetLastCustomerRate(_ context.Context, partyID, itemID string) (int64, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if partyID == "" || itemID == "" {
		return 0, false, nil
	}
	var docs []domain.Document
	for _, d := range r.documents {
		if d.PartyID == partyID && d.Status == "saved" {
			docs = append(docs, d)
		}
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].CreatedAt.After(docs[j].CreatedAt) })
	for _, d := range docs {
		for _, l := range d.Lines {
			if l.ItemID == itemID {
				return l.RatePaise, true, nil
			}
		}
	}
	return 0, false, nil
}

func (r *MemoryRepo) CreateDocument(_ context.Context, doc domain.Document) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	doc.ShopID = r.shop.ID
	if doc.DocType == "" {
		doc.DocType = "invoice"
	}
	if doc.Status == "" {
		doc.Status = "draft"
	}
	if doc.DocDate == "" {
		doc.DocDate, _ = PeriodRange("today", "", "")
	}
	if doc.DiscountType == "" {
		doc.DiscountType = "none"
	}
	if doc.PartyID != "" {
		if p, ok := r.parties[doc.PartyID]; ok {
			doc.Party = &p
			if doc.PlaceOfSupply == "" {
				doc.PlaceOfSupply = p.StateCode
			}
		}
	}
	if doc.Lines == nil {
		doc.Lines = []domain.DocumentLine{}
	}
	doc.Version = 1
	doc.CreatedAt = time.Now().UTC()
	doc.UpdatedAt = doc.CreatedAt
	r.documents[doc.ID] = doc
	return doc, nil
}

func (r *MemoryRepo) GetDocument(_ context.Context, id string) (domain.Document, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.documents[id]
	if !ok {
		return d, domain.ErrNotFound
	}
	if d.Status == "draft" && time.Since(d.UpdatedAt) > 24*time.Hour {
		return d, domain.ErrDraftExpired
	}
	return d, nil
}

func (r *MemoryRepo) ListDocuments(_ context.Context, f domain.DocumentFilter) ([]domain.Document, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(f.Search))
	var list []domain.Document
	for _, d := range r.documents {
		if f.Status != "" && d.Status != f.Status {
			continue
		}
		if f.PartyID != "" && d.PartyID != f.PartyID {
			continue
		}
		if f.DateFrom != "" && d.DocDate < f.DateFrom {
			continue
		}
		if f.DateTo != "" && d.DocDate > f.DateTo {
			continue
		}
		if q != "" {
			pName := ""
			if d.Party != nil {
				pName = strings.ToLower(d.Party.Name)
			}
			if !strings.Contains(strings.ToLower(d.Number), q) && !strings.Contains(pName, q) {
				continue
			}
		}
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool {
		if f.SortDesc {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].CreatedAt.Before(list[j].CreatedAt)
	})
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	start := (f.Page - 1) * f.PerPage
	if start >= len(list) {
		return []domain.Document{}, len(list), nil
	}
	end := start + f.PerPage
	if end > len(list) {
		end = len(list)
	}
	return list[start:end], len(list), nil
}

func (r *MemoryRepo) UpdateDocument(_ context.Context, doc domain.Document) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if doc.PartyID != "" {
		if p, ok := r.parties[doc.PartyID]; ok {
			doc.Party = &p
		}
	}
	doc.UpdatedAt = time.Now().UTC()
	doc.Version++
	r.documents[doc.ID] = doc
	return doc, nil
}

func (r *MemoryRepo) DeleteDocument(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[id]
	if !ok {
		return domain.ErrNotFound
	}
	if d.Status != "draft" {
		return domain.ErrValidationFailed
	}
	delete(r.documents, id)
	return nil
}

func (r *MemoryRepo) SaveInvoice(_ context.Context, id string, payment *domain.StagedPayment) (domain.SaveInvoiceResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[id]
	if !ok {
		return domain.SaveInvoiceResult{}, domain.ErrNotFound
	}
	if d.Status != "draft" || len(d.Lines) == 0 {
		return domain.SaveInvoiceResult{}, domain.ErrValidationFailed
	}
	if d.Number == "" {
		d.Number = FormatInvoiceNumber(time.Now(), r.invoiceSeq)
		r.invoiceSeq++
	}
	if payment != nil && payment.AmountPaise > 0 {
		d.Totals.PaidPaise += payment.AmountPaise
	}
	domain.ComputeDocumentTotals(&d, r.shop.StateCode)
	d.Status = "saved"
	d.UpdatedAt = time.Now().UTC()

	warnings := []domain.StockWarning{}
	for _, l := range d.Lines {
		if l.ItemID == "" {
			continue
		}
		if it, exists := r.items[l.ItemID]; exists {
			cur, _ := ParseDecimalMilliSigned(it.StockQty)
			dec := domain.ParseQtyMilli(l.Quantity)
			next := cur - dec
			it.StockQty = FormatQty(next)
			r.items[it.ID] = it
			if next <= domain.ParseQtyMilli(it.LowStockThreshold) {
				warnings = append(warnings, domain.StockWarning{Code: "low_stock", ItemID: it.ID, ItemName: it.Name, StockQty: it.StockQty})
			}
		}
	}

	if payment != nil && payment.AmountPaise > 0 && d.PartyID != "" {
		payID := uuid.NewString()
		p := domain.Payment{
			ID: payID, ShopID: r.shop.ID, PartyID: d.PartyID, InvoiceID: d.ID,
			AmountPaise: payment.AmountPaise, Mode: payment.Mode, PaymentDate: d.DocDate, CreatedAt: time.Now().UTC(),
		}
		r.payments[payID] = p
		r.allocations[payID] = []domain.PaymentAllocation{{InvoiceID: d.ID, Number: d.Number, AppliedPaise: payment.AmountPaise}}
	}

	var partyBal int64
	if d.PartyID != "" {
		if p, exists := r.parties[d.PartyID]; exists {
			p.BalancePaise += d.Totals.BalanceDuePaise
			dt := d.DocDate
			p.LastInvoiceDate = &dt
			r.parties[p.ID] = p
			d.Party = &p
			partyBal = p.BalancePaise
		}
	}
	r.documents[d.ID] = d
	return domain.SaveInvoiceResult{Document: d, StockWarnings: warnings, BalancePaise: partyBal}, nil
}

func (r *MemoryRepo) CancelInvoice(_ context.Context, id, reason string) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[id]
	if !ok {
		return d, domain.ErrNotFound
	}
	if d.Status != "saved" {
		return d, domain.ErrValidationFailed
	}
	d.Status = "cancelled"
	d.CancelReason = reason
	d.UpdatedAt = time.Now().UTC()
	for _, l := range d.Lines {
		if l.ItemID != "" {
			if it, exists := r.items[l.ItemID]; exists {
				cur, _ := ParseDecimalMilliSigned(it.StockQty)
				it.StockQty = FormatQty(cur + domain.ParseQtyMilli(l.Quantity))
				r.items[it.ID] = it
			}
		}
	}
	if d.PartyID != "" {
		if p, exists := r.parties[d.PartyID]; exists {
			p.BalancePaise -= d.Totals.BalanceDuePaise
			r.parties[p.ID] = p
			d.Party = &p
		}
	}
	r.documents[d.ID] = d
	return d, nil
}

func (r *MemoryRepo) ReopenInvoice(_ context.Context, id string) (domain.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[id]
	if !ok {
		return d, domain.ErrNotFound
	}
	if d.Status != "saved" {
		return d, domain.ErrValidationFailed
	}
	d.Status = "draft"
	d.UpdatedAt = time.Now().UTC()
	for _, l := range d.Lines {
		if l.ItemID != "" {
			if it, exists := r.items[l.ItemID]; exists {
				cur, _ := ParseDecimalMilliSigned(it.StockQty)
				it.StockQty = FormatQty(cur + domain.ParseQtyMilli(l.Quantity))
				r.items[it.ID] = it
			}
		}
	}
	if d.PartyID != "" {
		if p, exists := r.parties[d.PartyID]; exists {
			p.BalancePaise -= d.Totals.BalanceDuePaise
			r.parties[p.ID] = p
			d.Party = &p
		}
	}
	r.documents[d.ID] = d
	return d, nil
}

func (r *MemoryRepo) RecordPayment(_ context.Context, p domain.Payment) (domain.RecordPaymentResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	party, ok := r.parties[p.PartyID]
	if !ok {
		return domain.RecordPaymentResult{}, domain.ErrNotFound
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.ShopID = r.shop.ID
	if p.PaymentDate == "" {
		p.PaymentDate, _ = PeriodRange("today", "", "")
	}
	p.CreatedAt = time.Now().UTC()

	var targets []*domain.Document
	for id := range r.documents {
		d := r.documents[id]
		if d.Status == "saved" && d.Totals.BalanceDuePaise > 0 {
			if (p.InvoiceID != "" && d.ID == p.InvoiceID) || (p.InvoiceID == "" && d.PartyID == p.PartyID) {
				cp := d
				targets = append(targets, &cp)
			}
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].CreatedAt.Before(targets[j].CreatedAt) })

	rem := p.AmountPaise
	settled := []domain.PaymentAllocation{}
	for _, t := range targets {
		if rem <= 0 {
			break
		}
		apply := t.Totals.BalanceDuePaise
		if rem < apply {
			apply = rem
		}
		rem -= apply
		t.Totals.PaidPaise += apply
		t.Totals.BalanceDuePaise -= apply
		r.documents[t.ID] = *t
		settled = append(settled, domain.PaymentAllocation{InvoiceID: t.ID, Number: t.Number, AppliedPaise: apply})
	}

	party.BalancePaise -= p.AmountPaise
	if party.BalancePaise < 0 {
		party.BalancePaise = 0
	}
	party.AdvancePaise += rem
	r.parties[party.ID] = party
	r.payments[p.ID] = p
	r.allocations[p.ID] = settled
	return domain.RecordPaymentResult{Payment: p, Settled: settled, AdvancePaise: rem}, nil
}

func (r *MemoryRepo) ListPayments(_ context.Context, f domain.PaymentFilter) ([]domain.Payment, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []domain.Payment
	for _, p := range r.payments {
		if p.Voided {
			continue
		}
		if f.PartyID != "" && p.PartyID != f.PartyID {
			continue
		}
		if f.InvoiceID != "" && p.InvoiceID != f.InvoiceID {
			continue
		}
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	if list == nil {
		list = []domain.Payment{}
	}
	return list, len(list), nil
}

func (r *MemoryRepo) VoidPayment(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.payments[id]
	if !ok {
		return domain.ErrNotFound
	}
	if p.Voided {
		return domain.ErrValidationFailed
	}
	p.Voided = true
	r.payments[id] = p
	for _, a := range r.allocations[id] {
		if d, exists := r.documents[a.InvoiceID]; exists {
			d.Totals.PaidPaise -= a.AppliedPaise
			d.Totals.BalanceDuePaise += a.AppliedPaise
			r.documents[d.ID] = d
		}
	}
	if party, exists := r.parties[p.PartyID]; exists {
		party.BalancePaise += p.AmountPaise
		r.parties[party.ID] = party
	}
	return nil
}

func (r *MemoryRepo) GetSalesSummary(ctx context.Context, period, dateFrom, dateTo string) (domain.SalesSummaryReport, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	from, to := PeriodRange(period, dateFrom, dateTo)
	if period == "" {
		period = "today"
	}
	out := domain.SalesSummaryReport{Period: period, Series: []domain.SalesSeriesPoint{}}
	byDate := map[string]int64{}
	for _, d := range r.documents {
		if d.Status == "saved" && d.DocDate >= from && d.DocDate <= to {
			out.TotalPaise += d.Totals.TotalPaise
			out.BillCount++
			out.TaxPaise += d.Totals.CGSTPaise + d.Totals.SGSTPaise + d.Totals.IGSTPaise
			byDate[d.DocDate] += d.Totals.TotalPaise
		}
	}
	if out.BillCount > 0 {
		out.AvgBillPaise = out.TotalPaise / int64(out.BillCount)
	}
	for dt, tot := range byDate {
		out.Series = append(out.Series, domain.SalesSeriesPoint{Date: dt, TotalPaise: tot})
	}
	sort.Slice(out.Series, func(i, j int) bool { return out.Series[i].Date < out.Series[j].Date })
	r.mu.RUnlock()
	top, _ := r.GetTopItems(ctx, period, "value", 3)
	r.mu.RLock()
	out.TopItems = top
	return out, nil
}

func (r *MemoryRepo) GetOutstandingReceivables(_ context.Context, limit int) (domain.OutstandingReport, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	out := domain.OutstandingReport{Rows: []domain.OutstandingRow{}}
	for _, p := range r.parties {
		if p.BalancePaise > 0 {
			out.TotalPaise += p.BalancePaise
			oldest := ""
			if p.LastInvoiceDate != nil {
				oldest = *p.LastInvoiceDate
			}
			out.Rows = append(out.Rows, domain.OutstandingRow{
				PartyID: p.ID, Name: p.Name, Phone: p.Phone, DuePaise: p.BalancePaise, OldestInvoiceDate: oldest,
			})
		}
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].DuePaise > out.Rows[j].DuePaise })
	if len(out.Rows) > limit {
		out.Rows = out.Rows[:limit]
	}
	return out, nil
}

func (r *MemoryRepo) GetTopItems(_ context.Context, period, sortBy string, limit int) ([]domain.TopItemRow, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 10
	}
	from, to := PeriodRange(period, "", "")
	if period == "" {
		from, to = "1970-01-01", "2999-12-31"
	}
	type agg struct {
		row      domain.TopItemRow
		qtyMilli int64
	}
	byItem := map[string]*agg{}
	for _, d := range r.documents {
		if d.Status == "saved" && d.DocDate >= from && d.DocDate <= to {
			for _, l := range d.Lines {
				k := l.ItemID + "|" + l.ItemName
				if byItem[k] == nil {
					byItem[k] = &agg{row: domain.TopItemRow{ItemID: l.ItemID, Name: l.ItemName, Unit: l.Unit}}
				}
				byItem[k].qtyMilli += domain.ParseQtyMilli(l.Quantity)
				byItem[k].row.ValuePaise += l.AmountPaise
			}
		}
	}
	var out []domain.TopItemRow
	for _, a := range byItem {
		a.row.Quantity = FormatQty(a.qtyMilli)
		out = append(out, a.row)
	}
	sort.Slice(out, func(i, j int) bool {
		if sortBy == "quantity" {
			return domain.ParseQtyMilli(out[i].Quantity) > domain.ParseQtyMilli(out[j].Quantity)
		}
		return out[i].ValuePaise > out[j].ValuePaise
	})
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []domain.TopItemRow{}
	}
	return out, nil
}

func (r *MemoryRepo) GetLowStock(_ context.Context) ([]domain.LowStockRow, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []domain.LowStockRow{}
	for _, it := range r.items {
		if domain.ParseQtyMilli(it.StockQty) <= domain.ParseQtyMilli(it.LowStockThreshold) {
			out = append(out, domain.LowStockRow{
				ItemID: it.ID, Name: it.Name, StockQty: it.StockQty, Threshold: it.LowStockThreshold, Unit: it.Unit,
			})
		}
	}
	return out, nil
}

func (r *MemoryRepo) CreateSession(_ context.Context) (*domain.VoiceSession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess := &domain.VoiceSession{
		ID: uuid.NewString(), ShopID: r.shop.ID, State: domain.StateIDLE, PrevState: domain.StateIDLE, LastActivity: time.Now().UTC(),
	}
	r.sessions[sess.ID] = sess
	return sess, nil
}

func (r *MemoryRepo) GetSession(_ context.Context, id string) (*domain.VoiceSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sess, ok := r.sessions[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *sess
	return &cp, nil
}

func (r *MemoryRepo) SaveSession(_ context.Context, sess *domain.VoiceSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *sess
	r.sessions[sess.ID] = &cp
	return nil
}

func (r *MemoryRepo) DeleteSession(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions[id]
	if !ok {
		return domain.ErrNotFound
	}
	if sess.DraftID != "" {
		if d, exists := r.documents[sess.DraftID]; exists && d.Status == "draft" {
			delete(r.documents, d.ID)
		}
	}
	delete(r.sessions, id)
	return nil
}

func (r *MemoryRepo) LogTurn(_ context.Context, l domain.VoiceTurnLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turns[l.SessionID] = append([]domain.VoiceTurnLog{l}, r.turns[l.SessionID]...)
	return nil
}

func (r *MemoryRepo) ListTurns(_ context.Context, sessionID string, limit int) ([]domain.VoiceTurnLog, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.turns[sessionID]
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	if list == nil {
		list = []domain.VoiceTurnLog{}
	}
	return list, nil
}

func (r *MemoryRepo) MintConfirmationToken(_ context.Context, action, targetID, payloadHash string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tok := uuid.NewString()
	r.confirmToks[tok] = confirmToken{
		Action: action, TargetID: targetID, PayloadHash: payloadHash, ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}
	return tok, nil
}

func (r *MemoryRepo) ValidateConfirmationToken(_ context.Context, tok, action, targetID, payloadHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	ct, ok := r.confirmToks[tok]
	if !ok || ct.Used || time.Now().UTC().After(ct.ExpiresAt) || ct.Action != action || ct.TargetID != targetID || (ct.PayloadHash != "" && ct.PayloadHash != payloadHash) {
		return domain.ErrInvalidConfirm
	}
	ct.Used = true
	r.confirmToks[tok] = ct
	return nil
}

func (r *MemoryRepo) GetIdempotent(_ context.Context, key string) (int, []byte, string, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.idempotency[key]
	if !ok || time.Since(e.createdAt) > 24*time.Hour {
		return 0, nil, "", false, nil
	}
	return e.status, e.body, e.reqHash, true, nil
}

func (r *MemoryRepo) SetIdempotent(_ context.Context, key string, status int, body []byte, reqHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.idempotency[key]; !exists {
		r.idempotency[key] = idemEntry{status: status, body: body, reqHash: reqHash, createdAt: time.Now().UTC()}
	}
	return nil
}
