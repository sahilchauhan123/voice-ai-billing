package repository

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"bolobhai/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schemaSQL string

type PostgresRepo struct {
	pool *pgxpool.Pool
}

func NewPostgresRepo(ctx context.Context, dsn string) (*PostgresRepo, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	r := &PostgresRepo{pool: pool}
	if err := r.migrateAndSeed(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return r, nil
}

func (r *PostgresRepo) Close() { r.pool.Close() }

func (r *PostgresRepo) BackendKind() string { return "postgres" }

func (r *PostgresRepo) migrateAndSeed(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, schemaSQL); err != nil {
		return fmt.Errorf("schema migration: %w", err)
	}
	_, _ = r.pool.Exec(ctx, `ALTER TABLE voice_sessions ADD COLUMN IF NOT EXISTS messages JSONB`)

	var count int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM shops`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	shop := domain.Shop{
		ID:        DefaultShopID,
		Name:      "BoloBhai Voice Billing",
		GSTIN:     "03AABCG1234F1Z5",
		StateCode: "03",
		Address:   "Main Market, Ludhiana, Punjab",
		Phone:     "9876500001",
	}
	settingsBytes, _ := json.Marshal(DefaultSettings(shop))
	if _, err := tx.Exec(ctx,
		`INSERT INTO shops (id, name, gstin, state_code, address, phone, settings) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		shop.ID, shop.Name, shop.GSTIN, shop.StateCode, shop.Address, shop.Phone, settingsBytes); err != nil {
		return err
	}

	for _, p := range SeedParties(shop.ID) {
		if _, err := tx.Exec(ctx,
			`INSERT INTO parties (id, shop_id, name, phone, state_code, balance_paise) VALUES ($1,$2,$3,$4,$5,$6)`,
			p.ID, p.ShopID, p.Name, p.Phone, p.StateCode, p.BalancePaise); err != nil {
			return err
		}
	}

	for _, it := range SeedItems(shop.ID) {
		if _, err := tx.Exec(ctx,
			`INSERT INTO items (id, shop_id, name, unit, default_rate_paise, gst_rate_bps, hsn_sac, stock_qty, low_stock_threshold)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			it.ID, it.ShopID, it.Name, it.Unit, it.DefaultRatePaise, it.GSTRateBps, it.HSNSAC, it.StockQty, it.LowStockThreshold); err != nil {
			return err
		}
		for _, al := range it.Aliases {
			if _, err := tx.Exec(ctx, `INSERT INTO item_aliases (id, item_id, alias) VALUES ($1,$2,$3)`, al.ID, it.ID, al.Alias); err != nil {
				return err
			}
		}
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepo) GetShop(ctx context.Context) (domain.Shop, error) {
	var s domain.Shop
	err := r.pool.QueryRow(ctx, `SELECT id::text, name, gstin, state_code, address, phone FROM shops WHERE id = $1`, DefaultShopID).
		Scan(&s.ID, &s.Name, &s.GSTIN, &s.StateCode, &s.Address, &s.Phone)
	return s, err
}

func (r *PostgresRepo) GetSettings(ctx context.Context) (domain.Settings, error) {
	shop, err := r.GetShop(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	var raw []byte
	if err := r.pool.QueryRow(ctx, `SELECT settings FROM shops WHERE id = $1`, DefaultShopID).Scan(&raw); err != nil {
		return domain.Settings{}, err
	}
	cfg := DefaultSettings(shop)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	cfg.Company = domain.CompanySettings{
		Name: shop.Name, GSTIN: shop.GSTIN, StateCode: shop.StateCode, Address: shop.Address, Phone: shop.Phone,
	}
	cfg.Document.PricesIncludeTax = false
	return cfg, nil
}

func (r *PostgresRepo) UpdateSettings(ctx context.Context, patch map[string]interface{}) (domain.Settings, error) {
	cur, err := r.GetSettings(ctx)
	if err != nil {
		return cur, err
	}
	curBytes, _ := json.Marshal(cur)
	var merged map[string]interface{}
	_ = json.Unmarshal(curBytes, &merged)
	deepMerge(merged, patch)

	mergedBytes, _ := json.Marshal(merged)
	var next domain.Settings
	if err := json.Unmarshal(mergedBytes, &next); err != nil {
		return cur, domain.ErrValidationFailed
	}
	next.Document.PricesIncludeTax = false
	nextBytes, _ := json.Marshal(next)

	_, err = r.pool.Exec(ctx,
		`UPDATE shops SET name=$2, gstin=$3, state_code=$4, address=$5, phone=$6, settings=$7 WHERE id=$1`,
		DefaultShopID, next.Company.Name, next.Company.GSTIN, next.Company.StateCode, next.Company.Address, next.Company.Phone, nextBytes)
	return next, err
}

func deepMerge(dst, src map[string]interface{}) {
	for k, v := range src {
		if sm, ok := v.(map[string]interface{}); ok {
			if dm, ok2 := dst[k].(map[string]interface{}); ok2 {
				deepMerge(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
}

func (r *PostgresRepo) GetHomeSummary(ctx context.Context) (domain.HomeSummary, error) {
	today, _ := PeriodRange("today", "", "")
	var out domain.HomeSummary

	_ = r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(total_paise),0), COUNT(*) FROM documents WHERE shop_id=$1 AND status='saved' AND doc_date=$2`,
		DefaultShopID, today).Scan(&out.TodaySalePaise, &out.InvoicesToday)

	_ = r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(balance_paise),0) FROM parties WHERE shop_id=$1`,
		DefaultShopID).Scan(&out.OutstandingTotalPaise)

	_ = r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM items WHERE shop_id=$1 AND stock_qty <= low_stock_threshold`,
		DefaultShopID).Scan(&out.LowStockCount)

	rows, err := r.pool.Query(ctx,
		`SELECT d.id::text, d.number, COALESCE(p.name, 'Walk-in'), d.total_paise, d.status
		 FROM documents d LEFT JOIN parties p ON d.party_id = p.id
		 WHERE d.shop_id=$1 AND d.status='saved' ORDER BY d.created_at DESC LIMIT 5`, DefaultShopID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var ri domain.RecentInvoice
			if rows.Scan(&ri.ID, &ri.Number, &ri.PartyName, &ri.TotalPaise, &ri.Status) == nil {
				out.RecentInvoices = append(out.RecentInvoices, ri)
			}
		}
	}
	if out.RecentInvoices == nil {
		out.RecentInvoices = []domain.RecentInvoice{}
	}
	return out, nil
}

func (r *PostgresRepo) GetSTTPromptContext(ctx context.Context) (domain.STTPromptContext, error) {
	var out domain.STTPromptContext
	pRows, err := r.pool.Query(ctx, `SELECT name FROM parties WHERE shop_id=$1 ORDER BY created_at DESC LIMIT 30`, DefaultShopID)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var n string
			if pRows.Scan(&n) == nil {
				out.CustomerNames = append(out.CustomerNames, n)
			}
		}
	}
	iRows, err := r.pool.Query(ctx, `SELECT name FROM items WHERE shop_id=$1 ORDER BY created_at DESC LIMIT 30`, DefaultShopID)
	if err == nil {
		defer iRows.Close()
		for iRows.Next() {
			var n string
			if iRows.Scan(&n) == nil {
				out.ItemNames = append(out.ItemNames, n)
			}
		}
	}
	return out, nil
}

func (r *PostgresRepo) CreateParty(ctx context.Context, p domain.Party) (domain.Party, error) {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.ShopID = DefaultShopID
	_, err := r.pool.Exec(ctx,
		`INSERT INTO parties (id, shop_id, name, phone, gstin, state_code, address, balance_paise, advance_paise)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.ShopID, p.Name, p.Phone, p.GSTIN, p.StateCode, p.Address, p.BalancePaise, p.AdvancePaise)
	return p, err
}

func (r *PostgresRepo) ListParties(ctx context.Context, f domain.PartyFilter) ([]domain.Party, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	q := "%" + strings.ToLower(strings.TrimSpace(f.Search)) + "%"
	where := `shop_id=$1 AND (LOWER(name) LIKE $2 OR phone LIKE $2)`
	if f.HasBalance {
		where += ` AND balance_paise > 0`
	}

	var total int
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM parties WHERE `+where, DefaultShopID, q).Scan(&total)

	rows, err := r.pool.Query(ctx,
		`SELECT id::text, shop_id::text, name, phone, gstin, state_code, address, balance_paise, advance_paise, last_invoice_date, last_reminded_at
		 FROM parties WHERE `+where+` ORDER BY name ASC LIMIT $3 OFFSET $4`,
		DefaultShopID, q, f.PerPage, (f.Page-1)*f.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []domain.Party
	for rows.Next() {
		var p domain.Party
		if err := rows.Scan(&p.ID, &p.ShopID, &p.Name, &p.Phone, &p.GSTIN, &p.StateCode, &p.Address, &p.BalancePaise, &p.AdvancePaise, &p.LastInvoiceDate, &p.LastRemindedAt); err == nil {
			list = append(list, p)
		}
	}
	if list == nil {
		list = []domain.Party{}
	}
	return list, total, nil
}

func (r *PostgresRepo) GetParty(ctx context.Context, id string) (domain.Party, error) {
	var p domain.Party
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, shop_id::text, name, phone, gstin, state_code, address, balance_paise, advance_paise, last_invoice_date, last_reminded_at
		 FROM parties WHERE id=$1 AND shop_id=$2`, id, DefaultShopID).
		Scan(&p.ID, &p.ShopID, &p.Name, &p.Phone, &p.GSTIN, &p.StateCode, &p.Address, &p.BalancePaise, &p.AdvancePaise, &p.LastInvoiceDate, &p.LastRemindedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, domain.ErrNotFound
	}
	return p, err
}

func (r *PostgresRepo) UpdateParty(ctx context.Context, id string, patch map[string]interface{}) (domain.Party, error) {
	p, err := r.GetParty(ctx, id)
	if err != nil {
		return p, err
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
	_, err = r.pool.Exec(ctx,
		`UPDATE parties SET name=$2, phone=$3, gstin=$4, state_code=$5, address=$6 WHERE id=$1`,
		p.ID, p.Name, p.Phone, p.GSTIN, p.StateCode, p.Address)
	return p, err
}

func (r *PostgresRepo) GetPartyLedger(ctx context.Context, id string, dateFrom, dateTo string, page, perPage int) ([]domain.LedgerEntry, int, error) {
	if _, err := r.GetParty(ctx, id); err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	var entries []domain.LedgerEntry
	dRows, err := r.pool.Query(ctx,
		`SELECT doc_date, status, number, total_paise FROM documents WHERE party_id=$1 AND status IN ('saved','cancelled')`, id)
	if err == nil {
		defer dRows.Close()
		for dRows.Next() {
			var dt, st, num string
			var tot int64
			if dRows.Scan(&dt, &st, &num, &tot) == nil {
				if (dateFrom != "" && dt < dateFrom) || (dateTo != "" && dt > dateTo) {
					continue
				}
				entries = append(entries, domain.LedgerEntry{Date: dt, Type: "invoice", Ref: num, DebitPaise: tot})
				if st == "cancelled" {
					entries = append(entries, domain.LedgerEntry{Date: dt, Type: "cancel", Ref: num, CreditPaise: tot})
				}
			}
		}
	}

	pRows, err := r.pool.Query(ctx,
		`SELECT payment_date, mode, amount_paise FROM payments WHERE party_id=$1 AND voided=FALSE`, id)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var dt, mode string
			var amt int64
			if pRows.Scan(&dt, &mode, &amt) == nil {
				if (dateFrom != "" && dt < dateFrom) || (dateTo != "" && dt > dateTo) {
					continue
				}
				entries = append(entries, domain.LedgerEntry{Date: dt, Type: "payment", Ref: strings.ToUpper(mode), CreditPaise: amt})
			}
		}
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Date < entries[j].Date })
	var running int64
	for i := range entries {
		running += entries[i].DebitPaise - entries[i].CreditPaise
		entries[i].BalancePaise = running
	}

	total := len(entries)
	start := (page - 1) * perPage
	if start >= total {
		return []domain.LedgerEntry{}, total, nil
	}
	end := start + perPage
	if end > total {
		end = total
	}
	return entries[start:end], total, nil
}

func (r *PostgresRepo) MatchParty(ctx context.Context, query string, limit int) ([]domain.PartyMatch, error) {
	if limit <= 0 {
		limit = 5
	}
	list, _, err := r.ListParties(ctx, domain.PartyFilter{Page: 1, PerPage: 100})
	if err != nil {
		return nil, err
	}
	var out []domain.PartyMatch
	for _, p := range list {
		sc := domain.MatchScore(query, p.Name)
		if sc >= 0.35 {
			out = append(out, domain.PartyMatch{
				ID: p.ID, Name: p.Name, Score: sc, Phone: p.Phone, BalancePaise: p.BalancePaise,
			})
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

func (r *PostgresRepo) MarkPartyReminded(ctx context.Context, id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tag, err := r.pool.Exec(ctx, `UPDATE parties SET last_reminded_at=$2 WHERE id=$1`, id, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresRepo) CreateItem(ctx context.Context, it domain.Item, aliases []string) (domain.Item, error) {
	if it.ID == "" {
		it.ID = uuid.NewString()
	}
	it.ShopID = DefaultShopID
	if it.StockQty == "" {
		it.StockQty = "0.000"
	}
	if it.LowStockThreshold == "" {
		it.LowStockThreshold = "5.000"
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return it, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`INSERT INTO items (id, shop_id, name, unit, default_rate_paise, gst_rate_bps, hsn_sac, stock_qty, low_stock_threshold)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		it.ID, it.ShopID, it.Name, it.Unit, it.DefaultRatePaise, it.GSTRateBps, it.HSNSAC, it.StockQty, it.LowStockThreshold); err != nil {
		return it, err
	}
	for _, a := range aliases {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		al := domain.ItemAlias{ID: uuid.NewString(), ItemID: it.ID, Alias: a}
		if _, err := tx.Exec(ctx, `INSERT INTO item_aliases (id, item_id, alias) VALUES ($1,$2,$3)`, al.ID, it.ID, al.Alias); err != nil {
			return it, err
		}
		it.Aliases = append(it.Aliases, al)
	}
	return it, tx.Commit(ctx)
}

func (r *PostgresRepo) ListItems(ctx context.Context, f domain.ItemFilter) ([]domain.Item, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	q := "%" + strings.ToLower(strings.TrimSpace(f.Search)) + "%"
	where := `shop_id=$1 AND LOWER(name) LIKE $2`
	if f.LowStock {
		where += ` AND stock_qty <= low_stock_threshold`
	}

	var total int
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM items WHERE `+where, DefaultShopID, q).Scan(&total)

	rows, err := r.pool.Query(ctx,
		`SELECT id::text, shop_id::text, name, unit, default_rate_paise, gst_rate_bps, hsn_sac, stock_qty::text, low_stock_threshold::text
		 FROM items WHERE `+where+` ORDER BY name ASC LIMIT $3 OFFSET $4`,
		DefaultShopID, q, f.PerPage, (f.Page-1)*f.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []domain.Item
	for rows.Next() {
		var it domain.Item
		if rows.Scan(&it.ID, &it.ShopID, &it.Name, &it.Unit, &it.DefaultRatePaise, &it.GSTRateBps, &it.HSNSAC, &it.StockQty, &it.LowStockThreshold) == nil {
			list = append(list, it)
		}
	}
	if list == nil {
		list = []domain.Item{}
	}
	return list, total, nil
}

func (r *PostgresRepo) GetItem(ctx context.Context, id string) (domain.Item, error) {
	var it domain.Item
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, shop_id::text, name, unit, default_rate_paise, gst_rate_bps, hsn_sac, stock_qty::text, low_stock_threshold::text
		 FROM items WHERE id=$1 AND shop_id=$2`, id, DefaultShopID).
		Scan(&it.ID, &it.ShopID, &it.Name, &it.Unit, &it.DefaultRatePaise, &it.GSTRateBps, &it.HSNSAC, &it.StockQty, &it.LowStockThreshold)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, domain.ErrNotFound
	}
	if err != nil {
		return it, err
	}

	aRows, err := r.pool.Query(ctx, `SELECT id::text, alias FROM item_aliases WHERE item_id=$1`, it.ID)
	if err == nil {
		defer aRows.Close()
		for aRows.Next() {
			var al domain.ItemAlias
			if aRows.Scan(&al.ID, &al.Alias) == nil {
				it.Aliases = append(it.Aliases, al)
			}
		}
	}
	return it, nil
}

func (r *PostgresRepo) UpdateItem(ctx context.Context, id string, patch map[string]interface{}) (domain.Item, error) {
	it, err := r.GetItem(ctx, id)
	if err != nil {
		return it, err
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
	_, err = r.pool.Exec(ctx,
		`UPDATE items SET name=$2, unit=$3, default_rate_paise=$4, gst_rate_bps=$5, hsn_sac=$6, low_stock_threshold=$7 WHERE id=$1`,
		it.ID, it.Name, it.Unit, it.DefaultRatePaise, it.GSTRateBps, it.HSNSAC, it.LowStockThreshold)
	return it, err
}

func (r *PostgresRepo) MatchItem(ctx context.Context, query string, limit int) ([]domain.ItemMatch, error) {
	if limit <= 0 {
		limit = 5
	}
	list, _, err := r.ListItems(ctx, domain.ItemFilter{Page: 1, PerPage: 100})
	if err != nil {
		return nil, err
	}
	var out []domain.ItemMatch
	for _, it := range list {
		full, _ := r.GetItem(ctx, it.ID)
		best := domain.MatchScore(query, full.Name)
		for _, al := range full.Aliases {
			if sc := domain.MatchScore(query, al.Alias); sc > best {
				best = sc
			}
		}
		if best >= 0.35 {
			out = append(out, domain.ItemMatch{
				ID: full.ID, Name: full.Name, Score: best, Unit: full.Unit,
				RatePaise: full.DefaultRatePaise, StockQty: full.StockQty, GSTRateBps: full.GSTRateBps,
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

func (r *PostgresRepo) AddItemAlias(ctx context.Context, itemID, alias string) (domain.ItemAlias, error) {
	if _, err := r.GetItem(ctx, itemID); err != nil {
		return domain.ItemAlias{}, err
	}
	al := domain.ItemAlias{ID: uuid.NewString(), ItemID: itemID, Alias: strings.TrimSpace(alias)}
	_, err := r.pool.Exec(ctx, `INSERT INTO item_aliases (id, item_id, alias) VALUES ($1,$2,$3)`, al.ID, itemID, al.Alias)
	return al, err
}

func (r *PostgresRepo) DeleteItemAlias(ctx context.Context, itemID, aliasID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM item_aliases WHERE id=$1 AND item_id=$2`, aliasID, itemID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresRepo) AdjustStock(ctx context.Context, itemID, delta, reason, notes string) (string, error) {
	deltaMilli, err := ParseDecimalMilliSigned(delta)
	if err != nil {
		return "", domain.ErrValidationFailed
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var curStr string
	err = tx.QueryRow(ctx, `SELECT stock_qty::text FROM items WHERE id=$1 FOR UPDATE`, itemID).Scan(&curStr)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	curMilli, _ := ParseDecimalMilliSigned(curStr)
	nextQty := FormatQty(curMilli + deltaMilli)

	if _, err := tx.Exec(ctx, `UPDATE items SET stock_qty=$2 WHERE id=$1`, itemID, nextQty); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO stock_movements (id, item_id, delta, reason, notes) VALUES ($1,$2,$3,$4,$5)`,
		uuid.NewString(), itemID, delta, reason, notes); err != nil {
		return "", err
	}
	return nextQty, tx.Commit(ctx)
}

func (r *PostgresRepo) GetLastCustomerRate(ctx context.Context, partyID, itemID string) (int64, bool, error) {
	if partyID == "" || itemID == "" {
		return 0, false, nil
	}
	var rate int64
	err := r.pool.QueryRow(ctx,
		`SELECT dl.rate_paise FROM document_lines dl
		 JOIN documents d ON dl.document_id = d.id
		 WHERE d.party_id=$1 AND dl.item_id=$2 AND d.status='saved'
		 ORDER BY d.created_at DESC LIMIT 1`, partyID, itemID).Scan(&rate)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return rate, err == nil, err
}

func (r *PostgresRepo) CreateDocument(ctx context.Context, doc domain.Document) (domain.Document, error) {
	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	doc.ShopID = DefaultShopID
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
	doc.Version = 1
	doc.CreatedAt = time.Now().UTC()
	doc.UpdatedAt = doc.CreatedAt

	var partyID *string
	if doc.PartyID != "" {
		partyID = &doc.PartyID
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO documents (id, shop_id, session_id, doc_type, status, number, party_id, doc_date, due_date, place_of_supply, notes, discount_type, discount_value, version, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		doc.ID, doc.ShopID, doc.SessionID, doc.DocType, doc.Status, doc.Number, partyID, doc.DocDate, doc.DueDate, doc.PlaceOfSupply, doc.Notes, doc.DiscountType, doc.DiscountValue, doc.Version, doc.CreatedAt, doc.UpdatedAt)
	if err != nil {
		return doc, err
	}
	return r.GetDocument(ctx, doc.ID)
}

func (r *PostgresRepo) GetDocument(ctx context.Context, id string) (domain.Document, error) {
	var d domain.Document
	var partyID *string
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, shop_id::text, session_id, doc_type, status, number, party_id::text, doc_date, due_date, place_of_supply, notes, cancel_reason,
		        discount_type, discount_value, subtotal_paise, discount_paise, taxable_paise, cgst_paise, sgst_paise, igst_paise,
		        round_off_paise, total_paise, paid_paise, balance_due_paise, version, created_at, updated_at
		 FROM documents WHERE id=$1 AND shop_id=$2`, id, DefaultShopID).
		Scan(&d.ID, &d.ShopID, &d.SessionID, &d.DocType, &d.Status, &d.Number, &partyID, &d.DocDate, &d.DueDate, &d.PlaceOfSupply, &d.Notes, &d.CancelReason,
			&d.DiscountType, &d.DiscountValue, &d.Totals.SubtotalPaise, &d.Totals.DiscountPaise, &d.Totals.TaxablePaise, &d.Totals.CGSTPaise, &d.Totals.SGSTPaise, &d.Totals.IGSTPaise,
			&d.Totals.RoundOffPaise, &d.Totals.TotalPaise, &d.Totals.PaidPaise, &d.Totals.BalanceDuePaise, &d.Version, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, domain.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	if d.Status == "draft" && time.Since(d.UpdatedAt) > 24*time.Hour {
		return d, domain.ErrDraftExpired
	}
	if partyID != nil && *partyID != "" {
		d.PartyID = *partyID
		if p, err := r.GetParty(ctx, d.PartyID); err == nil {
			d.Party = &p
		}
	}

	rows, err := r.pool.Query(ctx,
		`SELECT id::text, document_id::text, position, COALESCE(item_id::text,''), item_name, quantity::text, unit, rate_paise, gst_rate_bps,
		        taxable_paise, cgst_paise, sgst_paise, igst_paise, amount_paise
		 FROM document_lines WHERE document_id=$1 ORDER BY position ASC`, d.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var l domain.DocumentLine
			if rows.Scan(&l.ID, &l.DocumentID, &l.Position, &l.ItemID, &l.ItemName, &l.Quantity, &l.Unit, &l.RatePaise, &l.GSTRateBps,
				&l.TaxablePaise, &l.CGSTPaise, &l.SGSTPaise, &l.IGSTPaise, &l.AmountPaise) == nil {
				d.Lines = append(d.Lines, l)
			}
		}
	}
	if d.Lines == nil {
		d.Lines = []domain.DocumentLine{}
	}
	return d, nil
}

func (r *PostgresRepo) ListDocuments(ctx context.Context, f domain.DocumentFilter) ([]domain.Document, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	conds := []string{`d.shop_id=$1`}
	args := []interface{}{DefaultShopID}
	idx := 2

	if f.Status != "" {
		conds = append(conds, fmt.Sprintf(`d.status=$%d`, idx))
		args = append(args, f.Status)
		idx++
	}
	if f.PartyID != "" {
		conds = append(conds, fmt.Sprintf(`d.party_id=$%d`, idx))
		args = append(args, f.PartyID)
		idx++
	}
	if f.DateFrom != "" {
		conds = append(conds, fmt.Sprintf(`d.doc_date >= $%d`, idx))
		args = append(args, f.DateFrom)
		idx++
	}
	if f.DateTo != "" {
		conds = append(conds, fmt.Sprintf(`d.doc_date <= $%d`, idx))
		args = append(args, f.DateTo)
		idx++
	}
	if f.Search != "" {
		conds = append(conds, fmt.Sprintf(`(LOWER(d.number) LIKE $%d OR LOWER(COALESCE(p.name,'')) LIKE $%d)`, idx, idx))
		args = append(args, "%"+strings.ToLower(f.Search)+"%")
		idx++
	}

	where := strings.Join(conds, " AND ")
	var total int
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents d LEFT JOIN parties p ON d.party_id=p.id WHERE `+where, args...).Scan(&total)

	order := "DESC"
	if !f.SortDesc {
		order = "ASC"
	}
	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.pool.Query(ctx,
		fmt.Sprintf(`SELECT d.id::text FROM documents d LEFT JOIN parties p ON d.party_id=p.id WHERE %s ORDER BY d.created_at %s LIMIT $%d OFFSET $%d`,
			where, order, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()

	var docs []domain.Document
	for _, id := range ids {
		if d, err := r.GetDocument(ctx, id); err == nil {
			docs = append(docs, d)
		}
	}
	if docs == nil {
		docs = []domain.Document{}
	}
	return docs, total, nil
}

func (r *PostgresRepo) UpdateDocument(ctx context.Context, doc domain.Document) (domain.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return doc, err
	}
	defer tx.Rollback(ctx)

	doc.UpdatedAt = time.Now().UTC()
	doc.Version++

	var partyID *string
	if doc.PartyID != "" {
		partyID = &doc.PartyID
	}
	_, err = tx.Exec(ctx,
		`UPDATE documents SET party_id=$2, doc_date=$3, due_date=$4, place_of_supply=$5, notes=$6,
		        discount_type=$7, discount_value=$8, subtotal_paise=$9, discount_paise=$10, taxable_paise=$11,
		        cgst_paise=$12, sgst_paise=$13, igst_paise=$14, round_off_paise=$15, total_paise=$16,
		        paid_paise=$17, balance_due_paise=$18, version=$19, updated_at=$20
		 WHERE id=$1`,
		doc.ID, partyID, doc.DocDate, doc.DueDate, doc.PlaceOfSupply, doc.Notes,
		doc.DiscountType, doc.DiscountValue, doc.Totals.SubtotalPaise, doc.Totals.DiscountPaise, doc.Totals.TaxablePaise,
		doc.Totals.CGSTPaise, doc.Totals.SGSTPaise, doc.Totals.IGSTPaise, doc.Totals.RoundOffPaise, doc.Totals.TotalPaise,
		doc.Totals.PaidPaise, doc.Totals.BalanceDuePaise, doc.Version, doc.UpdatedAt)
	if err != nil {
		return doc, err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM document_lines WHERE document_id=$1`, doc.ID); err != nil {
		return doc, err
	}
	for i, l := range doc.Lines {
		if l.ID == "" {
			l.ID = uuid.NewString()
		}
		l.Position = i + 1
		var itemID *string
		if l.ItemID != "" {
			itemID = &l.ItemID
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO document_lines (id, document_id, position, item_id, item_name, quantity, unit, rate_paise, gst_rate_bps, taxable_paise, cgst_paise, sgst_paise, igst_paise, amount_paise)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			l.ID, doc.ID, l.Position, itemID, l.ItemName, l.Quantity, l.Unit, l.RatePaise, l.GSTRateBps, l.TaxablePaise, l.CGSTPaise, l.SGSTPaise, l.IGSTPaise, l.AmountPaise); err != nil {
			return doc, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return doc, err
	}
	return r.GetDocument(ctx, doc.ID)
}

func (r *PostgresRepo) DeleteDocument(ctx context.Context, id string) error {
	d, err := r.GetDocument(ctx, id)
	if err != nil {
		return err
	}
	if d.Status != "draft" {
		return domain.ErrValidationFailed
	}
	_, err = r.pool.Exec(ctx, `DELETE FROM documents WHERE id=$1`, id)
	return err
}

func (r *PostgresRepo) SaveInvoice(ctx context.Context, id string, payment *domain.StagedPayment) (domain.SaveInvoiceResult, error) {
	doc, err := r.GetDocument(ctx, id)
	if err != nil {
		return domain.SaveInvoiceResult{}, err
	}
	if doc.Status != "draft" {
		return domain.SaveInvoiceResult{}, domain.ErrValidationFailed
	}
	if len(doc.Lines) == 0 {
		return domain.SaveInvoiceResult{}, domain.ErrValidationFailed
	}

	shop, err := r.GetShop(ctx)
	if err != nil {
		return domain.SaveInvoiceResult{}, err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.SaveInvoiceResult{}, err
	}
	defer tx.Rollback(ctx)

	if doc.Number == "" {
		var seq int
		if err := tx.QueryRow(ctx, `SELECT invoice_seq FROM shops WHERE id=$1 FOR UPDATE`, DefaultShopID).Scan(&seq); err != nil {
			return domain.SaveInvoiceResult{}, err
		}
		doc.Number = FormatInvoiceNumber(time.Now(), seq)
		if _, err := tx.Exec(ctx, `UPDATE shops SET invoice_seq = invoice_seq + 1 WHERE id=$1`, DefaultShopID); err != nil {
			return domain.SaveInvoiceResult{}, err
		}
	}

	if payment != nil && payment.AmountPaise > 0 {
		doc.Totals.PaidPaise += payment.AmountPaise
	}
	domain.ComputeDocumentTotals(&doc, shop.StateCode)
	doc.Status = "saved"
	doc.UpdatedAt = time.Now().UTC()

	if _, err := tx.Exec(ctx,
		`UPDATE documents SET status='saved', number=$2, subtotal_paise=$3, discount_paise=$4, taxable_paise=$5,
		        cgst_paise=$6, sgst_paise=$7, igst_paise=$8, round_off_paise=$9, total_paise=$10,
		        paid_paise=$11, balance_due_paise=$12, updated_at=$13 WHERE id=$1`,
		doc.ID, doc.Number, doc.Totals.SubtotalPaise, doc.Totals.DiscountPaise, doc.Totals.TaxablePaise,
		doc.Totals.CGSTPaise, doc.Totals.SGSTPaise, doc.Totals.IGSTPaise, doc.Totals.RoundOffPaise, doc.Totals.TotalPaise,
		doc.Totals.PaidPaise, doc.Totals.BalanceDuePaise, doc.UpdatedAt); err != nil {
		return domain.SaveInvoiceResult{}, err
	}

	var warnings []domain.StockWarning
	for _, l := range doc.Lines {
		if l.ItemID == "" {
			continue
		}
		var curStr, threshStr string
		if err := tx.QueryRow(ctx, `SELECT stock_qty::text, low_stock_threshold::text FROM items WHERE id=$1 FOR UPDATE`, l.ItemID).Scan(&curStr, &threshStr); err == nil {
			cur, _ := ParseDecimalMilliSigned(curStr)
			dec := domain.ParseQtyMilli(l.Quantity)
			next := cur - dec
			nextStr := FormatQty(next)
			_, _ = tx.Exec(ctx, `UPDATE items SET stock_qty=$2 WHERE id=$1`, l.ItemID, nextStr)
			_, _ = tx.Exec(ctx, `INSERT INTO stock_movements (id, item_id, delta, reason, ref_doc_id) VALUES ($1,$2,$3,'sale',$4)`,
				uuid.NewString(), l.ItemID, FormatQty(-dec), doc.ID)
			thresh := domain.ParseQtyMilli(threshStr)
			if next <= thresh {
				warnings = append(warnings, domain.StockWarning{Code: "low_stock", ItemID: l.ItemID, ItemName: l.ItemName, StockQty: nextStr})
			}
		}
	}
	if warnings == nil {
		warnings = []domain.StockWarning{}
	}

	if payment != nil && payment.AmountPaise > 0 && doc.PartyID != "" {
		payID := uuid.NewString()
		_, _ = tx.Exec(ctx,
			`INSERT INTO payments (id, shop_id, party_id, invoice_id, amount_paise, mode, payment_date) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			payID, DefaultShopID, doc.PartyID, doc.ID, payment.AmountPaise, payment.Mode, doc.DocDate)
		_, _ = tx.Exec(ctx,
			`INSERT INTO payment_allocations (id, payment_id, invoice_id, applied_paise) VALUES ($1,$2,$3,$4)`,
			uuid.NewString(), payID, doc.ID, payment.AmountPaise)
	}

	var partyBal int64
	if doc.PartyID != "" {
		_ = tx.QueryRow(ctx,
			`UPDATE parties SET balance_paise = balance_paise + $2, last_invoice_date = $3 WHERE id=$1 RETURNING balance_paise`,
			doc.PartyID, doc.Totals.BalanceDuePaise, doc.DocDate).Scan(&partyBal)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.SaveInvoiceResult{}, err
	}
	saved, _ := r.GetDocument(ctx, doc.ID)
	return domain.SaveInvoiceResult{Document: saved, StockWarnings: warnings, BalancePaise: partyBal}, nil
}

func (r *PostgresRepo) CancelInvoice(ctx context.Context, id, reason string) (domain.Document, error) {
	doc, err := r.GetDocument(ctx, id)
	if err != nil {
		return doc, err
	}
	if doc.Status != "saved" {
		return doc, domain.ErrValidationFailed
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return doc, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE documents SET status='cancelled', cancel_reason=$2, updated_at=NOW() WHERE id=$1`, doc.ID, reason); err != nil {
		return doc, err
	}
	for _, l := range doc.Lines {
		if l.ItemID == "" {
			continue
		}
		var curStr string
		if err := tx.QueryRow(ctx, `SELECT stock_qty::text FROM items WHERE id=$1 FOR UPDATE`, l.ItemID).Scan(&curStr); err == nil {
			cur, _ := ParseDecimalMilliSigned(curStr)
			inc := domain.ParseQtyMilli(l.Quantity)
			_, _ = tx.Exec(ctx, `UPDATE items SET stock_qty=$2 WHERE id=$1`, l.ItemID, FormatQty(cur+inc))
			_, _ = tx.Exec(ctx, `INSERT INTO stock_movements (id, item_id, delta, reason, ref_doc_id) VALUES ($1,$2,$3,'cancel_restore',$4)`,
				uuid.NewString(), l.ItemID, FormatQty(inc), doc.ID)
		}
	}
	if doc.PartyID != "" {
		_, _ = tx.Exec(ctx, `UPDATE parties SET balance_paise = balance_paise - $2 WHERE id=$1`, doc.PartyID, doc.Totals.BalanceDuePaise)
	}
	if err := tx.Commit(ctx); err != nil {
		return doc, err
	}
	return r.GetDocument(ctx, doc.ID)
}

func (r *PostgresRepo) ReopenInvoice(ctx context.Context, id string) (domain.Document, error) {
	doc, err := r.GetDocument(ctx, id)
	if err != nil {
		return doc, err
	}
	if doc.Status != "saved" {
		return doc, domain.ErrValidationFailed
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return doc, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE documents SET status='draft', updated_at=NOW() WHERE id=$1`, doc.ID); err != nil {
		return doc, err
	}
	for _, l := range doc.Lines {
		if l.ItemID == "" {
			continue
		}
		var curStr string
		if err := tx.QueryRow(ctx, `SELECT stock_qty::text FROM items WHERE id=$1 FOR UPDATE`, l.ItemID).Scan(&curStr); err == nil {
			cur, _ := ParseDecimalMilliSigned(curStr)
			inc := domain.ParseQtyMilli(l.Quantity)
			_, _ = tx.Exec(ctx, `UPDATE items SET stock_qty=$2 WHERE id=$1`, l.ItemID, FormatQty(cur+inc))
		}
	}
	if doc.PartyID != "" {
		_, _ = tx.Exec(ctx, `UPDATE parties SET balance_paise = balance_paise - $2 WHERE id=$1`, doc.PartyID, doc.Totals.BalanceDuePaise)
	}
	if err := tx.Commit(ctx); err != nil {
		return doc, err
	}
	return r.GetDocument(ctx, doc.ID)
}

func (r *PostgresRepo) RecordPayment(ctx context.Context, p domain.Payment) (domain.RecordPaymentResult, error) {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.ShopID = DefaultShopID
	if p.PaymentDate == "" {
		p.PaymentDate, _ = PeriodRange("today", "", "")
	}
	p.CreatedAt = time.Now().UTC()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.RecordPaymentResult{}, err
	}
	defer tx.Rollback(ctx)

	var partyBal int64
	if err := tx.QueryRow(ctx, `SELECT balance_paise FROM parties WHERE id=$1 FOR UPDATE`, p.PartyID).Scan(&partyBal); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RecordPaymentResult{}, domain.ErrNotFound
		}
		return domain.RecordPaymentResult{}, err
	}

	var invPtr *string
	if p.InvoiceID != "" {
		invPtr = &p.InvoiceID
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO payments (id, shop_id, party_id, invoice_id, amount_paise, mode, payment_date, notes, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.ShopID, p.PartyID, invPtr, p.AmountPaise, p.Mode, p.PaymentDate, p.Notes, p.CreatedAt); err != nil {
		return domain.RecordPaymentResult{}, err
	}

	rem := p.AmountPaise
	var settled []domain.PaymentAllocation

	query := `SELECT id::text, number, balance_due_paise, paid_paise FROM documents WHERE party_id=$1 AND status='saved' AND balance_due_paise > 0 ORDER BY doc_date ASC, created_at ASC`
	args := []interface{}{p.PartyID}
	if p.InvoiceID != "" {
		query = `SELECT id::text, number, balance_due_paise, paid_paise FROM documents WHERE id=$1 AND status='saved' AND balance_due_paise > 0`
		args = []interface{}{p.InvoiceID}
	}

	rows, err := tx.Query(ctx, query, args...)
	if err == nil {
		type target struct {
			id, num   string
			due, paid int64
		}
		var targets []target
		for rows.Next() {
			var t target
			if rows.Scan(&t.id, &t.num, &t.due, &t.paid) == nil {
				targets = append(targets, t)
			}
		}
		rows.Close()

		for _, t := range targets {
			if rem <= 0 {
				break
			}
			apply := t.due
			if rem < apply {
				apply = rem
			}
			rem -= apply
			_, _ = tx.Exec(ctx, `UPDATE documents SET paid_paise = paid_paise + $2, balance_due_paise = balance_due_paise - $2 WHERE id=$1`, t.id, apply)
			_, _ = tx.Exec(ctx, `INSERT INTO payment_allocations (id, payment_id, invoice_id, applied_paise) VALUES ($1,$2,$3,$4)`, uuid.NewString(), p.ID, t.id, apply)
			settled = append(settled, domain.PaymentAllocation{InvoiceID: t.id, Number: t.num, AppliedPaise: apply})
		}
	}
	if settled == nil {
		settled = []domain.PaymentAllocation{}
	}

	_, _ = tx.Exec(ctx, `UPDATE parties SET balance_paise = GREATEST(0, balance_paise - $2), advance_paise = advance_paise + $3 WHERE id=$1`, p.PartyID, p.AmountPaise, rem)

	if err := tx.Commit(ctx); err != nil {
		return domain.RecordPaymentResult{}, err
	}
	return domain.RecordPaymentResult{Payment: p, Settled: settled, AdvancePaise: rem}, nil
}

func (r *PostgresRepo) ListPayments(ctx context.Context, f domain.PaymentFilter) ([]domain.Payment, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	conds := []string{`shop_id=$1`, `voided=FALSE`}
	args := []interface{}{DefaultShopID}
	idx := 2
	if f.PartyID != "" {
		conds = append(conds, fmt.Sprintf(`party_id=$%d`, idx))
		args = append(args, f.PartyID)
		idx++
	}
	if f.InvoiceID != "" {
		conds = append(conds, fmt.Sprintf(`invoice_id=$%d`, idx))
		args = append(args, f.InvoiceID)
		idx++
	}
	where := strings.Join(conds, " AND ")
	var total int
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payments WHERE `+where, args...).Scan(&total)

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.pool.Query(ctx,
		fmt.Sprintf(`SELECT id::text, shop_id::text, party_id::text, COALESCE(invoice_id::text,''), amount_paise, mode, payment_date, notes, created_at
		 FROM payments WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, where, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []domain.Payment
	for rows.Next() {
		var p domain.Payment
		if rows.Scan(&p.ID, &p.ShopID, &p.PartyID, &p.InvoiceID, &p.AmountPaise, &p.Mode, &p.PaymentDate, &p.Notes, &p.CreatedAt) == nil {
			list = append(list, p)
		}
	}
	if list == nil {
		list = []domain.Payment{}
	}
	return list, total, nil
}

func (r *PostgresRepo) VoidPayment(ctx context.Context, id string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var partyID string
	var amt int64
	var voided bool
	if err := tx.QueryRow(ctx, `SELECT party_id::text, amount_paise, voided FROM payments WHERE id=$1 FOR UPDATE`, id).Scan(&partyID, &amt, &voided); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return err
	}
	if voided {
		return domain.ErrValidationFailed
	}

	_, _ = tx.Exec(ctx, `UPDATE payments SET voided=TRUE WHERE id=$1`, id)
	aRows, err := tx.Query(ctx, `SELECT invoice_id::text, applied_paise FROM payment_allocations WHERE payment_id=$1`, id)
	if err == nil {
		type alloc struct {
			inv string
			amt int64
		}
		var allocs []alloc
		for aRows.Next() {
			var a alloc
			if aRows.Scan(&a.inv, &a.amt) == nil {
				allocs = append(allocs, a)
			}
		}
		aRows.Close()
		for _, a := range allocs {
			_, _ = tx.Exec(ctx, `UPDATE documents SET paid_paise = paid_paise - $2, balance_due_paise = balance_due_paise + $2 WHERE id=$1`, a.inv, a.amt)
		}
	}
	_, _ = tx.Exec(ctx, `UPDATE parties SET balance_paise = balance_paise + $2 WHERE id=$1`, partyID, amt)
	return tx.Commit(ctx)
}

func (r *PostgresRepo) GetSalesSummary(ctx context.Context, period, dateFrom, dateTo string) (domain.SalesSummaryReport, error) {
	from, to := PeriodRange(period, dateFrom, dateTo)
	if period == "" {
		period = "today"
	}
	out := domain.SalesSummaryReport{Period: period}
	_ = r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(total_paise),0), COUNT(*), COALESCE(SUM(cgst_paise+sgst_paise+igst_paise),0)
		 FROM documents WHERE shop_id=$1 AND status='saved' AND doc_date >= $2 AND doc_date <= $3`,
		DefaultShopID, from, to).Scan(&out.TotalPaise, &out.BillCount, &out.TaxPaise)
	if out.BillCount > 0 {
		out.AvgBillPaise = out.TotalPaise / int64(out.BillCount)
	}

	sRows, err := r.pool.Query(ctx,
		`SELECT doc_date, COALESCE(SUM(total_paise),0) FROM documents WHERE shop_id=$1 AND status='saved' AND doc_date >= $2 AND doc_date <= $3 GROUP BY doc_date ORDER BY doc_date ASC`,
		DefaultShopID, from, to)
	if err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var pt domain.SalesSeriesPoint
			if sRows.Scan(&pt.Date, &pt.TotalPaise) == nil {
				out.Series = append(out.Series, pt)
			}
		}
	}
	if out.Series == nil {
		out.Series = []domain.SalesSeriesPoint{}
	}
	top, _ := r.GetTopItems(ctx, period, "value", 3)
	out.TopItems = top
	return out, nil
}

func (r *PostgresRepo) GetOutstandingReceivables(ctx context.Context, limit int) (domain.OutstandingReport, error) {
	if limit <= 0 {
		limit = 50
	}
	out := domain.OutstandingReport{}
	rows, err := r.pool.Query(ctx,
		`SELECT id::text, name, phone, balance_paise, COALESCE(last_invoice_date,'') FROM parties WHERE shop_id=$1 AND balance_paise > 0 ORDER BY balance_paise DESC LIMIT $2`,
		DefaultShopID, limit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var row domain.OutstandingRow
		if rows.Scan(&row.PartyID, &row.Name, &row.Phone, &row.DuePaise, &row.OldestInvoiceDate) == nil {
			out.TotalPaise += row.DuePaise
			out.Rows = append(out.Rows, row)
		}
	}
	if out.Rows == nil {
		out.Rows = []domain.OutstandingRow{}
	}
	return out, nil
}

func (r *PostgresRepo) GetTopItems(ctx context.Context, period, sortBy string, limit int) ([]domain.TopItemRow, error) {
	if limit <= 0 {
		limit = 10
	}
	from, to := PeriodRange(period, "", "")
	if period == "" {
		from, to = "1970-01-01", "2999-12-31"
	}
	orderCol := "val DESC"
	if sortBy == "quantity" {
		orderCol = "qty DESC"
	}
	rows, err := r.pool.Query(ctx,
		fmt.Sprintf(`SELECT COALESCE(dl.item_id::text,''), dl.item_name, SUM(dl.quantity)::text AS qty, MAX(dl.unit), SUM(dl.amount_paise) AS val
		 FROM document_lines dl JOIN documents d ON dl.document_id=d.id
		 WHERE d.shop_id=$1 AND d.status='saved' AND d.doc_date >= $2 AND d.doc_date <= $3
		 GROUP BY dl.item_id, dl.item_name ORDER BY %s LIMIT $4`, orderCol),
		DefaultShopID, from, to, limit)
	if err != nil {
		return []domain.TopItemRow{}, nil
	}
	defer rows.Close()
	var list []domain.TopItemRow
	for rows.Next() {
		var row domain.TopItemRow
		if rows.Scan(&row.ItemID, &row.Name, &row.Quantity, &row.Unit, &row.ValuePaise) == nil {
			list = append(list, row)
		}
	}
	if list == nil {
		list = []domain.TopItemRow{}
	}
	return list, nil
}

func (r *PostgresRepo) GetLowStock(ctx context.Context) ([]domain.LowStockRow, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id::text, name, stock_qty::text, low_stock_threshold::text, unit FROM items WHERE shop_id=$1 AND stock_qty <= low_stock_threshold ORDER BY stock_qty ASC`,
		DefaultShopID)
	if err != nil {
		return []domain.LowStockRow{}, nil
	}
	defer rows.Close()
	var list []domain.LowStockRow
	for rows.Next() {
		var row domain.LowStockRow
		if rows.Scan(&row.ItemID, &row.Name, &row.StockQty, &row.Threshold, &row.Unit) == nil {
			list = append(list, row)
		}
	}
	if list == nil {
		list = []domain.LowStockRow{}
	}
	return list, nil
}

func (r *PostgresRepo) CreateSession(ctx context.Context) (*domain.VoiceSession, error) {
	sess := &domain.VoiceSession{
		ID:           uuid.NewString(),
		ShopID:       DefaultShopID,
		State:        domain.StateIDLE,
		PrevState:    domain.StateIDLE,
		LastActivity: time.Now().UTC(),
	}
	if err := r.SaveSession(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

func (r *PostgresRepo) GetSession(ctx context.Context, id string) (*domain.VoiceSession, error) {
	var sess domain.VoiceSession
	var paRaw, spRaw, undoRaw, ccRaw, msgRaw []byte
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, shop_id::text, state, prev_state, draft_id, pending_action, staged_payment, undo_stack, choice_context, messages, fail_count, last_fail_kind, last_speech, last_activity
		 FROM voice_sessions WHERE id=$1`, id).
		Scan(&sess.ID, &sess.ShopID, &sess.State, &sess.PrevState, &sess.DraftID, &paRaw, &spRaw, &undoRaw, &ccRaw, &msgRaw, &sess.FailCount, &sess.LastFailKind, &sess.LastSpeech, &sess.LastActivity)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if len(paRaw) > 0 && string(paRaw) != "null" {
		_ = json.Unmarshal(paRaw, &sess.PendingAction)
	}
	if len(spRaw) > 0 && string(spRaw) != "null" {
		_ = json.Unmarshal(spRaw, &sess.StagedPayment)
	}
	if len(undoRaw) > 0 && string(undoRaw) != "null" {
		_ = json.Unmarshal(undoRaw, &sess.UndoStack)
	}
	if len(ccRaw) > 0 && string(ccRaw) != "null" {
		_ = json.Unmarshal(ccRaw, &sess.ChoiceContext)
	}
	if len(msgRaw) > 0 && string(msgRaw) != "null" {
		_ = json.Unmarshal(msgRaw, &sess.Messages)
	}
	return &sess, nil
}

func (r *PostgresRepo) SaveSession(ctx context.Context, sess *domain.VoiceSession) error {
	paBytes, _ := json.Marshal(sess.PendingAction)
	spBytes, _ := json.Marshal(sess.StagedPayment)
	undoBytes, _ := json.Marshal(sess.UndoStack)
	ccBytes, _ := json.Marshal(sess.ChoiceContext)
	msgBytes, _ := json.Marshal(sess.Messages)
	_, err := r.pool.Exec(ctx,
		`INSERT INTO voice_sessions (id, shop_id, state, prev_state, draft_id, pending_action, staged_payment, undo_stack, choice_context, messages, fail_count, last_fail_kind, last_speech, last_activity)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		 ON CONFLICT (id) DO UPDATE SET
		   state=$3, prev_state=$4, draft_id=$5, pending_action=$6, staged_payment=$7, undo_stack=$8,
		   choice_context=$9, messages=$10, fail_count=$11, last_fail_kind=$12, last_speech=$13, last_activity=$14`,
		sess.ID, sess.ShopID, string(sess.State), string(sess.PrevState), sess.DraftID, paBytes, spBytes, undoBytes, ccBytes, msgBytes,
		sess.FailCount, sess.LastFailKind, sess.LastSpeech, sess.LastActivity)
	return err
}

func (r *PostgresRepo) DeleteSession(ctx context.Context, id string) error {
	sess, err := r.GetSession(ctx, id)
	if err != nil {
		return err
	}
	if sess.DraftID != "" {
		_, _ = r.pool.Exec(ctx, `DELETE FROM documents WHERE id=$1 AND status='draft'`, sess.DraftID)
	}
	_, err = r.pool.Exec(ctx, `DELETE FROM voice_sessions WHERE id=$1`, id)
	return err
}

func (r *PostgresRepo) LogTurn(ctx context.Context, l domain.VoiceTurnLog) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO voice_turns (turn_id, session_id, transcript_raw, transcript_norm, intent, reply, planner, llm_model, stt_ms, llm_ms, tts_ms, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT (turn_id) DO NOTHING`,
		l.TurnID, l.SessionID, l.TranscriptRaw, l.TranscriptNorm, l.Intent, l.Reply, l.Planner, l.LLMModel, l.SttMs, l.LlmMs, l.TtsMs, l.CreatedAt)
	return err
}

func (r *PostgresRepo) ListTurns(ctx context.Context, sessionID string, limit int) ([]domain.VoiceTurnLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.pool.Query(ctx,
		`SELECT turn_id::text, transcript_raw, transcript_norm, intent, reply, planner, llm_model, stt_ms, llm_ms, tts_ms, created_at
		 FROM voice_turns WHERE session_id=$1 ORDER BY created_at DESC LIMIT $2`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []domain.VoiceTurnLog
	for rows.Next() {
		var l domain.VoiceTurnLog
		if rows.Scan(&l.TurnID, &l.TranscriptRaw, &l.TranscriptNorm, &l.Intent, &l.Reply, &l.Planner, &l.LLMModel, &l.SttMs, &l.LlmMs, &l.TtsMs, &l.CreatedAt) == nil {
			list = append(list, l)
		}
	}
	if list == nil {
		list = []domain.VoiceTurnLog{}
	}
	return list, nil
}

func (r *PostgresRepo) MintConfirmationToken(ctx context.Context, action, targetID, payloadHash string) (string, error) {
	tok := uuid.NewString()
	_, err := r.pool.Exec(ctx,
		`INSERT INTO confirmation_tokens (token, action, target_id, payload_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		tok, action, targetID, payloadHash, time.Now().UTC().Add(5*time.Minute))
	return tok, err
}

func (r *PostgresRepo) ValidateConfirmationToken(ctx context.Context, tok, action, targetID, payloadHash string) error {
	var dbAction, dbTarget, dbHash string
	var exp time.Time
	var used bool
	err := r.pool.QueryRow(ctx,
		`SELECT action, target_id, payload_hash, expires_at, used FROM confirmation_tokens WHERE token=$1`, tok).
		Scan(&dbAction, &dbTarget, &dbHash, &exp, &used)
	if err != nil {
		return domain.ErrInvalidConfirm
	}
	if used || time.Now().UTC().After(exp) || dbAction != action || dbTarget != targetID || (dbHash != "" && dbHash != payloadHash) {
		return domain.ErrInvalidConfirm
	}
	_, _ = r.pool.Exec(ctx, `UPDATE confirmation_tokens SET used=TRUE WHERE token=$1`, tok)
	return nil
}

func (r *PostgresRepo) GetIdempotent(ctx context.Context, key string) (int, []byte, string, bool, error) {
	var status int
	var body []byte
	var reqHash string
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, `SELECT status_code, response_body, req_hash, created_at FROM idempotency_keys WHERE key=$1`, key).
		Scan(&status, &body, &reqHash, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, "", false, nil
	}
	if err != nil {
		return 0, nil, "", false, err
	}
	if time.Since(createdAt) > 24*time.Hour {
		return 0, nil, "", false, nil
	}
	return status, body, reqHash, true, nil
}

func (r *PostgresRepo) SetIdempotent(ctx context.Context, key string, status int, body []byte, reqHash string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO idempotency_keys (key, req_hash, status_code, response_body) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (key) DO NOTHING`, key, reqHash, status, body)
	return err
}
