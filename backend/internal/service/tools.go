package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"bolobhai/internal/domain"

	"github.com/google/uuid"
)

func toolDef(name, desc string, props map[string]interface{}, required []string) domain.ToolDef {
	if required == nil {
		required = []string{}
	}
	return domain.ToolDef{
		Type: "function",
		Function: map[string]interface{}{
			"name":        name,
			"description": desc,
			"parameters": map[string]interface{}{
				"type":       "object",
				"properties": props,
				"required":   required,
			},
		},
	}
}

func BoloBhaiTools() []domain.ToolDef {
	return []domain.ToolDef{
		toolDef("match_party", "Fuzzy-search existing customers by name", map[string]interface{}{
			"query": map[string]interface{}{"type": "string"},
		}, []string{"query"}),
		toolDef("get_parties", "List or count customers with optional search, has_balance filter, and pagination", map[string]interface{}{
			"search":      map[string]interface{}{"type": "string"},
			"has_balance": map[string]interface{}{"type": "boolean"},
			"page":        map[string]interface{}{"type": "integer"},
			"per_page":    map[string]interface{}{"type": "integer"},
		}, nil),
		toolDef("create_party", "Create a new customer record (only call when user gave at least the customer name)", map[string]interface{}{
			"name":  map[string]interface{}{"type": "string"},
			"phone": map[string]interface{}{"type": "string"},
		}, []string{"name"}),
		toolDef("create_item", "Create a new product/item in the catalog", map[string]interface{}{
			"name":         map[string]interface{}{"type": "string"},
			"unit":         map[string]interface{}{"type": "string", "description": "e.g. kg, bag, pcs, ltr"},
			"rate":         map[string]interface{}{"type": "number", "description": "Default selling rate in rupees"},
			"gst_percent":  map[string]interface{}{"type": "number", "description": "GST rate in percent (0, 5, 18, 40)"},
			"stock_qty":    map[string]interface{}{"type": "string", "description": "Optional opening stock"},
		}, []string{"name", "rate"}),
		toolDef("create_draft", "Start a new draft invoice (optionally for a customer party_id or customer_name)", map[string]interface{}{
			"party_id":      map[string]interface{}{"type": "string"},
			"customer_name": map[string]interface{}{"type": "string"},
		}, nil),
		toolDef("add_line", "Add a line item to the active draft invoice (creates draft if none active)", map[string]interface{}{
			"item_name": map[string]interface{}{"type": "string"},
			"quantity":  map[string]interface{}{"type": "string"},
			"unit":      map[string]interface{}{"type": "string"},
			"rate":      map[string]interface{}{"type": "number", "description": "Optional rate in rupees"},
		}, []string{"item_name", "quantity"}),
		toolDef("update_line", "Update quantity or rate on a draft line (line_ref can be item name, 1-based number, or 'last')", map[string]interface{}{
			"line_ref": map[string]interface{}{"type": "string"},
			"quantity": map[string]interface{}{"type": "string"},
			"rate":     map[string]interface{}{"type": "number", "description": "Rate in rupees"},
		}, []string{"line_ref"}),
		toolDef("remove_line", "Remove a line from the active draft", map[string]interface{}{
			"line_ref": map[string]interface{}{"type": "string"},
		}, []string{"line_ref"}),
		toolDef("set_discount", "Apply invoice-level discount (kind: percent or flat)", map[string]interface{}{
			"kind":  map[string]interface{}{"type": "string", "enum": []string{"percent", "flat", "none"}},
			"value": map[string]interface{}{"type": "number"},
		}, []string{"kind", "value"}),
		toolDef("discard_draft", "Discard the current unsaved draft invoice", map[string]interface{}{}, nil),
		toolDef("propose_save_invoice", "Propose saving/finalizing the active draft invoice (triggers HITL confirmation)", map[string]interface{}{
			"payment_amount": map[string]interface{}{"type": "number", "description": "Optional rupees paid now"},
			"payment_mode":   map[string]interface{}{"type": "string", "enum": []string{"cash", "upi"}},
		}, nil),
		toolDef("propose_record_payment", "Propose recording a standalone payment from a customer (triggers HITL confirmation)", map[string]interface{}{
			"customer_name": map[string]interface{}{"type": "string"},
			"amount":        map[string]interface{}{"type": "number"},
			"mode":          map[string]interface{}{"type": "string", "enum": []string{"cash", "upi"}},
		}, []string{"customer_name", "amount"}),
		toolDef("get_party_balance", "Get a customer's current balance and ledger entries with optional date_from, date_to, page, per_page", map[string]interface{}{
			"customer_name": map[string]interface{}{"type": "string"},
			"date_from":     map[string]interface{}{"type": "string", "description": "YYYY-MM-DD"},
			"date_to":       map[string]interface{}{"type": "string", "description": "YYYY-MM-DD"},
			"page":          map[string]interface{}{"type": "integer"},
			"per_page":      map[string]interface{}{"type": "integer"},
		}, []string{"customer_name"}),
		toolDef("get_sales_summary", "Get sales summary for a period (today, yesterday, this_week, this_month, last_month, custom) with optional date_from/date_to", map[string]interface{}{
			"period":    map[string]interface{}{"type": "string"},
			"date_from": map[string]interface{}{"type": "string", "description": "YYYY-MM-DD"},
			"date_to":   map[string]interface{}{"type": "string", "description": "YYYY-MM-DD"},
		}, []string{"period"}),
		toolDef("get_invoices", "Query invoices with optional filters (customer_name, search, status), sorting (sort_order: desc|asc), and pagination (page, per_page). For 'last bill', use sort_order='desc', per_page=1.", map[string]interface{}{
			"customer_name": map[string]interface{}{"type": "string"},
			"search":        map[string]interface{}{"type": "string", "description": "Invoice number or keyword"},
			"status":        map[string]interface{}{"type": "string", "enum": []string{"saved", "draft", "cancelled"}},
			"page":          map[string]interface{}{"type": "integer"},
			"per_page":      map[string]interface{}{"type": "integer"},
			"sort_order":    map[string]interface{}{"type": "string", "enum": []string{"desc", "asc"}},
		}, nil),
		toolDef("show_invoice", "Show an invoice's PDF preview, download button, and WhatsApp share button in the UI (defaults to the latest saved invoice if no number/customer_name is given)", map[string]interface{}{
			"number":        map[string]interface{}{"type": "string"},
			"customer_name": map[string]interface{}{"type": "string"},
		}, nil),
		toolDef("get_outstanding", "Get customers who owe money with optional min_due_rupees, sort_by (due|oldest_days), page, per_page", map[string]interface{}{
			"min_due_rupees": map[string]interface{}{"type": "number"},
			"sort_by":        map[string]interface{}{"type": "string", "enum": []string{"due", "oldest_days"}},
			"page":           map[string]interface{}{"type": "integer"},
			"per_page":       map[string]interface{}{"type": "integer"},
		}, nil),
		toolDef("get_items", "Search/list catalog items, check rates/stock, or list low-stock items (low_stock=true)", map[string]interface{}{
			"search":    map[string]interface{}{"type": "string"},
			"low_stock": map[string]interface{}{"type": "boolean"},
			"page":      map[string]interface{}{"type": "integer"},
			"per_page":  map[string]interface{}{"type": "integer"},
		}, nil),
		toolDef("adjust_stock", "Adjust an item's stock by delta (positive for stock in, negative for damaged)", map[string]interface{}{
			"item_name": map[string]interface{}{"type": "string"},
			"delta":     map[string]interface{}{"type": "string"},
			"reason":    map[string]interface{}{"type": "string", "enum": []string{"opening", "correction", "damaged"}},
		}, []string{"item_name", "delta"}),
		toolDef("send_reminder", "Build a WhatsApp payment reminder preview for a customer", map[string]interface{}{
			"customer_name": map[string]interface{}{"type": "string"},
		}, []string{"customer_name"}),
	}
}

func (e *DialogueEngine) executeTool(ctx context.Context, sess *domain.VoiceSession, name, argsJSON string, extra map[string]interface{}) (string, bool) {
	var args map[string]interface{}
	_ = json.Unmarshal([]byte(argsJSON), &args)
	if args == nil {
		args = map[string]interface{}{}
	}
	str := func(k string) string {
		if v, ok := args[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprintf("%v", v))
		}
		return ""
	}
	num := func(k string) (float64, bool) {
		v, ok := args[k]
		if !ok || v == nil {
			return 0, false
		}
		switch t := v.(type) {
		case float64:
			return t, true
		default:
			var f float64
			_, err := fmt.Sscanf(fmt.Sprintf("%v", t), "%f", &f)
			return f, err == nil
		}
	}
	jsonOut := func(v interface{}) string {
		b, _ := json.Marshal(v)
		return string(b)
	}

	switch name {
	case "match_party":
		matches, _ := e.repo.MatchParty(ctx, str("query"), 4)
		return jsonOut(matches), false

	case "get_parties":
		page, perPage := 1, 20
		if pg, ok := num("page"); ok && pg >= 1 {
			page = int(pg)
		}
		if pp, ok := num("per_page"); ok && pp >= 1 && pp <= 100 {
			perPage = int(pp)
		}
		hasBal, _ := args["has_balance"].(bool)
		list, total, _ := e.repo.ListParties(ctx, domain.PartyFilter{
			Search:     str("search"),
			HasBalance: hasBal,
			Page:       page,
			PerPage:    perPage,
		})
		return jsonOut(map[string]interface{}{"data": list, "total": total, "page": page, "per_page": perPage}), false

	case "create_party":
		pName := str("name")
		if pName == "" {
			return `{"error":"name is required"}`, false
		}
		created, err := e.repo.CreateParty(ctx, domain.Party{Name: pName, Phone: str("phone"), StateCode: "03"})
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		return jsonOut(created), false

	case "create_item":
		iName := str("name")
		if iName == "" {
			return `{"error":"name is required"}`, false
		}
		unit := str("unit")
		if unit == "" {
			unit = "pcs"
		}
		rate, _ := num("rate")
		gstPct, ok := num("gst_percent")
		if !ok {
			gstPct = 18
		}
		created, err := e.repo.CreateItem(ctx, domain.Item{
			Name:             iName,
			Unit:             unit,
			DefaultRatePaise: int64(math.Round(rate * 100)),
			GSTRateBps:       int32(math.Round(gstPct * 100)),
			StockQty:         str("stock_qty"),
		}, nil)
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		return jsonOut(created), false

	case "create_draft":
		pid := str("party_id")
		if pid == "" && str("customer_name") != "" {
			if m, _ := e.repo.MatchParty(ctx, str("customer_name"), 1); len(m) > 0 && m[0].Score >= 0.5 {
				pid = m[0].ID
			}
		}
		var place string
		if pid != "" {
			if p, err := e.repo.GetParty(ctx, pid); err == nil {
				place = p.StateCode
			}
		}
		doc, err := e.repo.CreateDocument(ctx, domain.Document{
			DocType: "invoice", Status: "draft", PartyID: pid, PlaceOfSupply: place, SessionID: sess.ID,
		})
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		sess.DraftID = doc.ID
		sess.State = domain.StateCOLLECTINGItems
		sess.UndoStack = nil
		return jsonOut(map[string]interface{}{"draft_id": doc.ID, "customer": doc.Party, "total": domain.FormatINR(doc.Totals.TotalPaise)}), false

	case "add_line":
		itemMatches, _ := e.repo.MatchItem(ctx, str("item_name"), 4)
		if len(itemMatches) == 0 || itemMatches[0].Score < 0.45 {
			return jsonOut(map[string]string{
				"error":   "item_not_found",
				"message": fmt.Sprintf("'%s' is not in the item catalog. Ask the user if they want to add it first.", str("item_name")),
			}), false
		}
		if len(itemMatches) >= 2 && itemMatches[0].Score < 0.99 && (itemMatches[0].Score-itemMatches[1].Score) < 0.15 {
			return jsonOut(map[string]interface{}{
				"error":      "ambiguous_item",
				"candidates": itemMatches,
				"message":    "Multiple similar items found. Ask the user which one they want.",
			}), false
		}
		if sess.DraftID == "" {
			doc, err := e.repo.CreateDocument(ctx, domain.Document{DocType: "invoice", Status: "draft", SessionID: sess.ID})
			if err != nil {
				return jsonOut(map[string]string{"error": err.Error()}), false
			}
			sess.DraftID = doc.ID
		}
		if cur, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
			sess.UndoStack = append(sess.UndoStack, cur)
		}
		qty := str("quantity")
		if qty == "" {
			qty = "1.000"
		} else if !strings.Contains(qty, ".") {
			qty += ".000"
		}
		var ratePtr *int64
		if r, ok := num("rate"); ok && r > 0 {
			rp := int64(math.Round(r * 100))
			ratePtr = &rp
		}
		out, err := e.billing.AddLine(ctx, sess.DraftID, AddLineInput{
			ItemName: str("item_name"), Quantity: qty, Unit: str("unit"), RatePaise: ratePtr,
		})
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		sess.State = domain.StateCOLLECTINGItems
		sess.HighlightLine = out.Line.Position
		return jsonOut(map[string]interface{}{
			"line": out.Line, "total_formatted": domain.FormatINR(out.Totals.TotalPaise),
		}), false

	case "update_line":
		if sess.DraftID == "" {
			return `{"error":"no active draft"}`, false
		}
		if cur, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
			sess.UndoStack = append(sess.UndoStack, cur)
		}
		var qtyPtr *string
		if q := str("quantity"); q != "" {
			if !strings.Contains(q, ".") {
				q += ".000"
			}
			qtyPtr = &q
		}
		var ratePtr *int64
		if r, ok := num("rate"); ok && r >= 0 {
			rp := int64(math.Round(r * 100))
			ratePtr = &rp
		}
		line, totals, err := e.billing.UpdateLine(ctx, sess.DraftID, str("line_ref"), qtyPtr, nil, ratePtr)
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		sess.HighlightLine = line.Position
		return jsonOut(map[string]interface{}{"line": line, "total_formatted": domain.FormatINR(totals.TotalPaise)}), false

	case "remove_line":
		if sess.DraftID == "" {
			return `{"error":"no active draft"}`, false
		}
		totals, err := e.billing.RemoveLine(ctx, sess.DraftID, str("line_ref"))
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		return jsonOut(map[string]interface{}{"total_formatted": domain.FormatINR(totals.TotalPaise)}), false

	case "set_discount":
		if sess.DraftID == "" {
			return `{"error":"no active draft"}`, false
		}
		kind := str("kind")
		v, _ := num("value")
		totals, err := e.billing.SetDiscount(ctx, sess.DraftID, kind, int64(math.Round(v*100)))
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		return jsonOut(map[string]interface{}{"total_formatted": domain.FormatINR(totals.TotalPaise)}), false

	case "discard_draft":
		if sess.DraftID != "" {
			_ = e.repo.DeleteDocument(ctx, sess.DraftID)
		}
		sess.State = domain.StateIDLE
		sess.DraftID = ""
		sess.PendingAction = nil
		sess.StagedPayment = nil
		sess.UndoStack = nil
		return `{"discarded":true}`, false

	case "propose_save_invoice":
		if sess.DraftID == "" {
			return `{"error":"no active draft"}`, false
		}
		d, err := e.repo.GetDocument(ctx, sess.DraftID)
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		if amt, ok := num("payment_amount"); ok && amt > 0 {
			mode := str("payment_mode")
			if mode == "" {
				mode = "cash"
			}
			sess.StagedPayment = &domain.StagedPayment{AmountPaise: int64(math.Round(amt * 100)), Mode: mode}
			d.Totals.PaidPaise = sess.StagedPayment.AmountPaise
			shop, _ := e.repo.GetShop(ctx)
			domain.ComputeDocumentTotals(&d, shop.StateCode)
			d, _ = e.repo.UpdateDocument(ctx, d)
		}
		sess.State = domain.StateAWAITSaveConfirm
		sess.PendingAction = &domain.PendingAction{
			ID:        uuid.NewString(),
			Kind:      "save_invoice",
			Summary:   fmt.Sprintf("Save %s", domain.FormatINR(d.Totals.TotalPaise)),
			Payload:   map[string]interface{}{"doc_id": d.ID},
			ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
		}
		return jsonOut(map[string]interface{}{"awaiting_confirmation": true, "total": domain.FormatINR(d.Totals.TotalPaise)}), true

	case "propose_record_payment":
		matches, _ := e.repo.MatchParty(ctx, str("customer_name"), 1)
		if len(matches) == 0 {
			return `{"error":"customer not found"}`, false
		}
		amt, _ := num("amount")
		amtPaise := int64(math.Round(amt * 100))
		mode := str("mode")
		if mode == "" {
			mode = "cash"
		}
		sess.PrevState = sess.State
		sess.State = domain.StateAWAITPayment
		pa := &domain.PendingAction{
			ID:        uuid.NewString(),
			Kind:      "record_payment",
			Summary:   fmt.Sprintf("%s %s (%s)", matches[0].Name, domain.FormatINR(amtPaise), mode),
			Payload:   map[string]interface{}{"party_id": matches[0].ID, "amount_paise": amtPaise, "mode": mode},
			ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
		}
		sess.PendingAction = pa
		extra["confirm_data"] = map[string]interface{}{
			"kind": "payment", "label": matches[0].Name + " (" + mode + ")",
			"value_paise": amtPaise, "readback_words": domain.FormatRupeesSpeech(amtPaise), "pending_action": pa,
		}
		return jsonOut(map[string]interface{}{"awaiting_confirmation": true, "amount": domain.FormatINR(amtPaise)}), true

	case "get_party_balance":
		matches, _ := e.repo.MatchParty(ctx, str("customer_name"), 1)
		if len(matches) == 0 {
			return `{"error":"customer not found"}`, false
		}
		p, _ := e.repo.GetParty(ctx, matches[0].ID)
		page, perPage := 1, 5
		if pg, ok := num("page"); ok && pg >= 1 {
			page = int(pg)
		}
		if pp, ok := num("per_page"); ok && pp >= 1 && pp <= 50 {
			perPage = int(pp)
		}
		ledger, _, _ := e.repo.GetPartyLedger(ctx, p.ID, str("date_from"), str("date_to"), page, perPage)
		extra["force_view"] = "balance_card"
		extra["view_data"] = map[string]interface{}{"customer": p, "balance_paise": p.BalancePaise, "entries": ledger}
		return jsonOut(map[string]interface{}{"customer": p.Name, "balance": domain.FormatINR(p.BalancePaise), "entries": ledger}), false

	case "get_sales_summary":
		period := str("period")
		if period == "" {
			period = "today"
		}
		rep, _ := e.repo.GetSalesSummary(ctx, period, str("date_from"), str("date_to"))
		extra["force_view"] = "sales_summary"
		extra["view_data"] = map[string]interface{}{
			"period": rep.Period, "total": rep.TotalPaise, "bill_count": rep.BillCount, "series": rep.Series, "top_items": rep.TopItems,
		}
		return jsonOut(map[string]interface{}{"period": rep.Period, "total": domain.FormatINR(rep.TotalPaise), "bills": rep.BillCount}), false

	case "get_invoices":
		page, perPage := 1, 5
		if p, ok := num("page"); ok && p >= 1 {
			page = int(p)
		}
		if pp, ok := num("per_page"); ok && pp >= 1 && pp <= 50 {
			perPage = int(pp)
		}
		status := str("status")
		if status == "" {
			status = "saved"
		}
		f := domain.DocumentFilter{
			Status:   status,
			Search:   str("search"),
			SortDesc: str("sort_order") != "asc",
			Page:     page,
			PerPage:  perPage,
		}
		if cn := str("customer_name"); cn != "" {
			if m, _ := e.repo.MatchParty(ctx, cn, 1); len(m) > 0 {
				f.PartyID = m[0].ID
			}
		}
		docs, total, _ := e.repo.ListDocuments(ctx, f)
		var out []map[string]interface{}
		for _, d := range docs {
			pName := "Walk-in"
			if d.Party != nil {
				pName = d.Party.Name
			}
			out = append(out, map[string]interface{}{
				"number": d.Number, "customer": pName, "date": d.DocDate,
				"total": domain.FormatINR(d.Totals.TotalPaise), "due": domain.FormatINR(d.Totals.BalanceDuePaise),
			})
		}
		return jsonOut(map[string]interface{}{"data": out, "page": page, "per_page": perPage, "total": total}), false

	case "show_invoice":
		f := domain.DocumentFilter{Status: "saved", Search: str("number"), SortDesc: true, Page: 1, PerPage: 1}
		if cn := str("customer_name"); cn != "" {
			if m, _ := e.repo.MatchParty(ctx, cn, 1); len(m) > 0 {
				f.PartyID = m[0].ID
			}
		}
		docs, _, _ := e.repo.ListDocuments(ctx, f)
		if len(docs) == 0 {
			return `{"error":"no saved invoice found"}`, false
		}
		d := docs[0]
		waURL := ""
		if share, err := e.billing.BuildWhatsAppShare(ctx, d.ID); err == nil {
			waURL = share.WhatsAppURL
		}
		extra["force_view"] = "invoice_saved"
		extra["view_data"] = map[string]interface{}{
			"invoice_id":   d.ID,
			"number":       d.Number,
			"total_paise":  d.Totals.TotalPaise,
			"due_paise":    d.Totals.BalanceDuePaise,
			"whatsapp_url": waURL,
		}
		return jsonOut(map[string]interface{}{"number": d.Number, "total": domain.FormatINR(d.Totals.TotalPaise), "shown_in_ui": true}), false

	case "get_outstanding":
		rep, _ := e.repo.GetOutstandingReceivables(ctx, 100)
		minDuePaise := int64(0)
		if md, ok := num("min_due_rupees"); ok && md > 0 {
			minDuePaise = int64(math.Round(md * 100))
		}
		var filtered []domain.OutstandingRow
		var filteredTotal int64
		for _, r := range rep.Rows {
			if r.DuePaise >= minDuePaise {
				filtered = append(filtered, r)
				filteredTotal += r.DuePaise
			}
		}
		if filtered == nil {
			filtered = []domain.OutstandingRow{}
		}
		rep.Rows = filtered
		rep.TotalPaise = filteredTotal
		extra["force_view"] = "outstanding_list"
		extra["view_data"] = rep
		return jsonOut(map[string]interface{}{"total": domain.FormatINR(rep.TotalPaise), "count": len(rep.Rows), "rows": rep.Rows}), false

	case "get_items":
		lowOnly, _ := args["low_stock"].(bool)
		if lowOnly {
			rows, _ := e.repo.GetLowStock(ctx)
			extra["force_view"] = "low_stock_list"
			extra["view_data"] = map[string]interface{}{"rows": rows}
			return jsonOut(map[string]interface{}{"count": len(rows), "items": rows}), false
		}
		page, perPage := 1, 20
		if pg, ok := num("page"); ok && pg >= 1 {
			page = int(pg)
		}
		if pp, ok := num("per_page"); ok && pp >= 1 && pp <= 50 {
			perPage = int(pp)
		}
		items, total, _ := e.repo.ListItems(ctx, domain.ItemFilter{Search: str("search"), Page: page, PerPage: perPage})
		return jsonOut(map[string]interface{}{"data": items, "page": page, "per_page": perPage, "total": total}), false

	case "adjust_stock":
		matches, _ := e.repo.MatchItem(ctx, str("item_name"), 1)
		if len(matches) == 0 {
			return `{"error":"item not found"}`, false
		}
		reason := str("reason")
		if reason == "" {
			reason = "correction"
		}
		nextQty, err := e.repo.AdjustStock(ctx, matches[0].ID, str("delta"), reason, "Voice agent")
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		return jsonOut(map[string]interface{}{"name": matches[0].Name, "stock_qty": nextQty, "unit": matches[0].Unit}), false

	case "send_reminder":
		matches, _ := e.repo.MatchParty(ctx, str("customer_name"), 1)
		if len(matches) == 0 {
			return `{"error":"customer not found"}`, false
		}
		rem, err := e.billing.BuildPaymentReminder(ctx, matches[0].ID, "default")
		if err != nil {
			return jsonOut(map[string]string{"error": err.Error()}), false
		}
		extra["force_view"] = "reminder_preview"
		extra["view_data"] = map[string]interface{}{"message_text": rem.Message, "phone": matches[0].Phone, "whatsapp_url": rem.WhatsAppURL}
		return jsonOut(map[string]interface{}{"customer": matches[0].Name, "ready": true}), false
	}
	return `{"error":"unknown tool"}`, false
}

