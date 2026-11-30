package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"bolobhai/internal/domain"

	"github.com/google/uuid"
)

type DialogueEngine struct {
	repo        domain.Repository
	billing     *BillingService
	transcriber domain.Transcriber
	parser      domain.IntentParser
	agent       domain.AgentClient
	planner     domain.ViewPlanner
}

func NewDialogueEngine(repo domain.Repository, billing *BillingService, tr domain.Transcriber, parser domain.IntentParser, planner domain.ViewPlanner) *DialogueEngine {
	e := &DialogueEngine{
		repo:        repo,
		billing:     billing,
		transcriber: tr,
		parser:      parser,
		planner:     planner,
	}
	if ac, ok := parser.(domain.AgentClient); ok {
		e.agent = ac
	}
	return e
}

func (e *DialogueEngine) IsConfigured() bool {
	return (e.agent != nil && e.agent.IsConfigured()) || e.parser.IsConfigured() || e.transcriber.IsConfigured()
}

func (e *DialogueEngine) HandleEvent(ctx context.Context, sessionID string, req domain.EventRequest) (*domain.TurnResponse, error) {
	sess, err := e.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	sess.LastActivity = time.Now().UTC()
	if req.TurnID == "" {
		req.TurnID = uuid.NewString()
	}

	var resp *domain.TurnResponse
	switch req.Type {
	case "text":
		resp, err = e.processText(ctx, sess, req.TurnID, req.Text, 0)
	case "confirm":
		resp, err = e.handleConfirm(ctx, sess, req.TurnID, req.PendingActionID)
	case "deny":
		resp, err = e.handleDeny(ctx, sess, req.TurnID)
	case "select":
		resp, err = e.handleSelect(ctx, sess, req.TurnID, req.Value)
	case "undo":
		resp, err = e.handleUndo(ctx, sess, req.TurnID)
	case "action":
		resp, err = e.handleAction(ctx, sess, req.TurnID, req.Action)
	default:
		resp, err = e.processText(ctx, sess, req.TurnID, req.Text, 0)
	}
	if err != nil {
		return nil, err
	}
	_ = e.repo.SaveSession(ctx, sess)
	return resp, nil
}

func (e *DialogueEngine) HandleAudioTurn(ctx context.Context, sessionID, turnID string, audio []byte, filename string) (*domain.TurnResponse, error) {
	sess, err := e.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if turnID == "" {
		turnID = uuid.NewString()
	}
	sess.LastActivity = time.Now().UTC()

	if !e.transcriber.IsConfigured() {
		home, _ := e.repo.GetHomeSummary(ctx)
		v, _ := e.planner.Plan(ctx, sess, nil, &home, map[string]interface{}{
			"force_view": "error_banner",
			"view_data": map[string]interface{}{
				"kind":    "provider_down",
				"message": "GROQ_API_KEY not set. Use Web Speech mic or type/tap below.",
			},
		})
		_ = e.repo.SaveSession(ctx, sess)
		return &domain.TurnResponse{
			TurnID: turnID, Intent: "error", State: sess.State, View: v,
			DisplayText: "API key not set — use Web Speech or type below.",
			SpeechText:  "API key not set.",
			MicState:    "idle", Planner: e.planner.Name(), DemoMode: true,
		}, nil
	}

	sttCtx, _ := e.repo.GetSTTPromptContext(ctx)
	promptStr := strings.Join(append(sttCtx.CustomerNames, sttCtx.ItemNames...), ", ")

	t0 := time.Now()
	tr, err := e.transcriber.Transcribe(ctx, audio, filename, promptStr)
	sttMs := time.Since(t0).Milliseconds()

	if err != nil || tr.DurationSec < 0.4 || tr.NoSpeechProb > 0.6 || tr.AvgLogprob < -1.0 {
		sess.FailCount++
		sess.LastFailKind = "not_heard"
		msg := "Could not hear clearly. Please speak again."
		v, _ := e.planner.Plan(ctx, sess, nil, nil, map[string]interface{}{
			"force_view": "error_banner",
			"view_data": map[string]interface{}{
				"kind":              "not_heard",
				"message":           msg,
				"candidate_intents": candidateIntentsIfRepeated(sess.FailCount),
			},
		})
		_ = e.repo.SaveSession(ctx, sess)
		return &domain.TurnResponse{
			TurnID: turnID, Intent: "not_heard", State: sess.State, View: v,
			DisplayText: msg, SpeechText: msg, MicState: "idle", Planner: e.planner.Name(),
		}, nil
	}

	resp, err := e.processText(ctx, sess, turnID, tr.Text, sttMs)
	if err != nil {
		return nil, err
	}
	_ = e.repo.SaveSession(ctx, sess)
	return resp, nil
}

func candidateIntentsIfRepeated(fails int) []string {
	if fails < 2 {
		return nil
	}
	return []string{"New Bill", "Today's Sales", "Outstanding"}
}

func (e *DialogueEngine) handleAction(ctx context.Context, sess *domain.VoiceSession, turnID, action string) (*domain.TurnResponse, error) {
	switch action {
	case "save":
		return e.proposeSave(ctx, sess, turnID)
	case "discard":
		if sess.DraftID != "" {
			_ = e.repo.DeleteDocument(ctx, sess.DraftID)
		}
		sess.State = domain.StateIDLE
		sess.DraftID = ""
		sess.PendingAction = nil
		sess.StagedPayment = nil
		sess.UndoStack = nil
		home, _ := e.repo.GetHomeSummary(ctx)
		v, _ := e.planner.Plan(ctx, sess, nil, &home, nil)
		return e.finishTurn(ctx, sess, turnID, "", "", "discard", nil, v, "Draft discarded.", "Draft discarded.", "idle", "", 0, 0), nil
	default:
		home, _ := e.repo.GetHomeSummary(ctx)
		v, _ := e.planner.Plan(ctx, sess, nil, &home, nil)
		return e.finishTurn(ctx, sess, turnID, "", "", action, nil, v, "Done.", "Done.", "idle", "", 0, 0), nil
	}
}

func buildDraftSummary(d *domain.Document) string {
	if d == nil {
		return "none"
	}
	cust := "Walk-in"
	if d.Party != nil {
		cust = d.Party.Name
	}
	var parts []string
	for _, l := range d.Lines {
		parts = append(parts, fmt.Sprintf("%d: %s (%s %s @ %s)", l.Position, l.ItemName, strings.TrimSuffix(l.Quantity, ".000"), l.Unit, domain.FormatINR(l.RatePaise)))
	}
	return fmt.Sprintf("customer=%s; lines=[%s]; total=%s", cust, strings.Join(parts, ", "), domain.FormatINR(d.Totals.TotalPaise))
}

func (e *DialogueEngine) processText(ctx context.Context, sess *domain.VoiceSession, turnID, raw string, sttMs int64) (*domain.TurnResponse, error) {
	if e.agent != nil && e.agent.IsConfigured() {
		resp, err := e.runAgentLoop(ctx, sess, turnID, raw, sttMs)
		if err == nil {
			return resp, nil
		}
		log.Printf("WARN: agent loop failed (%v), falling back to deterministic parser", err)
	}
	return e.processDeterministicFallback(ctx, sess, turnID, raw, sttMs)
}

// runAgentLoop runs the LLM tool-calling loop (up to 5 steps) and replies in the user's language.
func (e *DialogueEngine) runAgentLoop(ctx context.Context, sess *domain.VoiceSession, turnID, raw string, sttMs int64) (*domain.TurnResponse, error) {
	var draft *domain.Document
	if sess.DraftID != "" {
		if d, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
			draft = &d
		}
	}

	sysPrompt := fmt.Sprintf(`You are BoloBhai, a voice-first retail billing assistant.
Current state: %s | Active draft: %s

Rules:
1. ALWAYS reply in the EXACT SAME language and script the user used (Hindi, Hinglish, English, Punjabi, Marathi, etc.).
2. If the user's request is missing required details (e.g. "add customer" without a name, "payment" without amount), DO NOT call a write tool—simply ask a short clarifying question for the missing info.
3. For billing, reports, stock, recent bills, or customer actions, ALWAYS call the appropriate read/write tool first (e.g. get_recent_invoices for "last bill"). You may call multiple tools in sequence.
4. NEVER invent rupee totals or balances; only quote exact values returned by tools.
5. Keep replies short (1-2 sentences, voice-friendly).
6. NEVER include internal UUIDs, IDs, JSON, or Markdown formatting (like **bold**) in your reply—speak naturally.`, sess.State, buildDraftSummary(draft))

	sess.Messages = append(sess.Messages, domain.ChatMessage{Role: "user", Content: raw})
	if len(sess.Messages) > 16 {
		sess.Messages = sess.Messages[len(sess.Messages)-16:]
	}

	tools := BoloBhaiTools()
	extra := map[string]interface{}{}
	var lastTool string
	var modelUsed string
	t0 := time.Now()

	for step := 0; step < 8; step++ {
		msgs := append([]domain.ChatMessage{{Role: "system", Content: sysPrompt}}, sess.Messages...)
		res, err := e.agent.ChatWithTools(ctx, msgs, tools)
		if err != nil {
			return nil, err
		}
		modelUsed = res.Model

		if len(res.ToolCalls) == 0 {
			reply := strings.TrimSpace(res.Content)
			if reply == "" {
				reply = "Could you please repeat that?"
			}
			sess.Messages = append(sess.Messages, domain.ChatMessage{Role: "assistant", Content: reply})
			if len(sess.Messages) > 16 {
				sess.Messages = sess.Messages[len(sess.Messages)-16:]
			}

			var updatedDraft *domain.Document
			if sess.DraftID != "" {
				if d, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
					updatedDraft = &d
				}
			}
			home, _ := e.repo.GetHomeSummary(ctx)
			var v domain.View
			if sess.State == domain.StateIDLE && extra["force_view"] == nil {
				v = domain.View{V: 1, Type: "none", Data: nil}
			} else {
				v, _ = e.planner.Plan(ctx, sess, updatedDraft, &home, extra)
			}
			intentName := lastTool
			if intentName == "" {
				intentName = "clarify"
			}
			return e.finishTurn(ctx, sess, turnID, raw, raw, intentName, nil, v, reply, reply, "speaking", modelUsed, sttMs, time.Since(t0).Milliseconds()), nil
		}

		sess.Messages = append(sess.Messages, domain.ChatMessage{
			Role:      "assistant",
			Content:   res.Content,
			ToolCalls: res.ToolCalls,
		})

		stopHITL := false
		for _, tc := range res.ToolCalls {
			lastTool = tc.Function.Name
			out, hitl := e.executeTool(ctx, sess, tc.Function.Name, tc.Function.Arguments, extra)
			sess.Messages = append(sess.Messages, domain.ChatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    out,
			})
			if hitl {
				stopHITL = true
			}
		}

		if stopHITL {
			var updatedDraft *domain.Document
			if sess.DraftID != "" {
				if d, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
					updatedDraft = &d
				}
			}
			home, _ := e.repo.GetHomeSummary(ctx)
			var v domain.View
			if sess.State == domain.StateIDLE && extra["force_view"] == nil {
				v = domain.View{V: 1, Type: "none", Data: nil}
			} else {
				v, _ = e.planner.Plan(ctx, sess, updatedDraft, &home, extra)
			}
			summary := "Please confirm."
			if sess.PendingAction != nil {
				summary = sess.PendingAction.Summary
			}
			return e.finishTurn(ctx, sess, turnID, raw, raw, lastTool, nil, v, summary, summary, "speaking", modelUsed, sttMs, time.Since(t0).Milliseconds()), nil
		}
	}

	home, _ := e.repo.GetHomeSummary(ctx)
	v, _ := e.planner.Plan(ctx, sess, draft, &home, extra)
	return e.finishTurn(ctx, sess, turnID, raw, raw, lastTool, nil, v, "Done.", "Done.", "idle", modelUsed, sttMs, time.Since(t0).Milliseconds()), nil
}

func (e *DialogueEngine) processDeterministicFallback(ctx context.Context, sess *domain.VoiceSession, turnID, raw string, sttMs int64) (*domain.TurnResponse, error) {
	norm := domain.NormalizeHinglish(raw)
	var draft *domain.Document
	if sess.DraftID != "" {
		if d, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
			draft = &d
		}
	}

	t0 := time.Now()
	intentRes, err := e.parser.Parse(ctx, norm, sess.State, buildDraftSummary(draft))
	llmMs := time.Since(t0).Milliseconds()
	if err != nil {
		return nil, err
	}

	actions := intentRes.NormalizedActions()
	if len(actions) == 0 {
		actions = []domain.IntentAction{{Intent: "unknown"}}
	}

	var lastResp *domain.TurnResponse
	var summaries []string
	for i, act := range actions {
		resp, err := e.executeIntent(ctx, sess, turnID, raw, norm, act, intentRes.Model, sttMs, llmMs)
		if err != nil {
			return nil, err
		}
		lastResp = resp
		if resp.DisplayText != "" {
			summaries = append(summaries, resp.DisplayText)
		}
		if i < len(actions)-1 && (sess.PendingAction != nil ||
			sess.State == domain.StateAWAITChoice ||
			sess.State == domain.StateAWAITMasterConfirm ||
			sess.State == domain.StateAWAITDestructiveConf ||
			sess.State == domain.StateAWAITSaveConfirm ||
			resp.Intent == "error" ||
			resp.Intent == "unknown") {
			break
		}
	}
	if len(summaries) > 1 && lastResp != nil {
		joined := strings.Join(summaries, " ")
		lastResp.DisplayText = joined
		lastResp.SpeechText = joined
	}
	return lastResp, nil
}

func (e *DialogueEngine) executeIntent(ctx context.Context, sess *domain.VoiceSession, turnID, raw, norm string, intentRes domain.IntentAction, modelName string, sttMs, llmMs int64) (*domain.TurnResponse, error) {
	var draft *domain.Document
	if sess.DraftID != "" {
		if d, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
			draft = &d
		}
	}

	switch intentRes.Intent {
	case "create_invoice":
		custName, _ := intentRes.Slots["customer_name"].(string)
		if strings.TrimSpace(custName) == "" {
			sess.State = domain.StateAWAITCustomer
			v, _ := e.planner.Plan(ctx, sess, draft, nil, nil)
			return e.finishTurn(ctx, sess, turnID, raw, norm, intentRes.Intent, intentRes.Slots, v, "Which customer is this bill for?", "Which customer is this bill for?", "speaking", modelName, sttMs, llmMs), nil
		}
		matches, _ := e.repo.MatchParty(ctx, custName, 4)
		if len(matches) >= 2 && matches[0].Score < 0.99 && (matches[0].Score-matches[1].Score) < 0.15 {
			var opts []map[string]interface{}
			for _, m := range matches {
				ph4 := ""
				if len(m.Phone) >= 4 {
					ph4 = "..." + m.Phone[len(m.Phone)-4:] + " • "
				}
				opts = append(opts, map[string]interface{}{
					"id":       m.ID,
					"label":    m.Name,
					"sublabel": ph4 + domain.FormatINR(m.BalancePaise) + " due",
				})
			}
			sess.PrevState = sess.State
			sess.State = domain.StateAWAITChoice
			sess.ChoiceContext = map[string]interface{}{"kind": "party_for_invoice", "options": opts}
			v, _ := e.planner.Plan(ctx, sess, draft, nil, map[string]interface{}{
				"choice_data": map[string]interface{}{"prompt": fmt.Sprintf("Select customer for '%s':", custName), "options": opts},
			})
			return e.finishTurn(ctx, sess, turnID, raw, norm, intentRes.Intent, intentRes.Slots, v, "Select customer.", "Select customer.", "speaking", modelName, sttMs, llmMs), nil
		}

		var partyID, place string
		partyName := "New bill"
		if len(matches) > 0 && matches[0].Score >= 0.5 {
			partyID = matches[0].ID
			if p, err := e.repo.GetParty(ctx, partyID); err == nil {
				place = p.StateCode
				partyName = p.Name
			}
		}
		created, err := e.repo.CreateDocument(ctx, domain.Document{
			DocType: "invoice", Status: "draft", PartyID: partyID, PlaceOfSupply: place, SessionID: sess.ID,
		})
		if err != nil {
			return nil, err
		}
		sess.DraftID = created.ID
		sess.State = domain.StateCOLLECTINGItems
		sess.UndoStack = nil
		reply := fmt.Sprintf("%s. Which item?", partyName)
		v, _ := e.planner.Plan(ctx, sess, &created, nil, nil)
		return e.finishTurn(ctx, sess, turnID, raw, norm, intentRes.Intent, intentRes.Slots, v, reply, reply, "speaking", modelName, sttMs, llmMs), nil

	case "add_line":
		if draft == nil {
			created, err := e.repo.CreateDocument(ctx, domain.Document{DocType: "invoice", Status: "draft", SessionID: sess.ID})
			if err != nil {
				return nil, err
			}
			sess.DraftID = created.ID
			draft = &created
		}
		sess.UndoStack = append(sess.UndoStack, *draft)
		sess.State = domain.StateCOLLECTINGItems

		linesSlot := extractLinesSlot(intentRes.Slots)
		var lastOut AddLineOutput
		for _, ls := range linesSlot {
			iName, _ := ls["item_name"].(string)
			qtyStr := fmt.Sprintf("%v", ls["quantity"])
			if qtyStr == "" || qtyStr == "<nil>" {
				qtyStr = "1.000"
			} else if !strings.Contains(qtyStr, ".") {
				qtyStr += ".000"
			}
			unit, _ := ls["unit"].(string)
			var ratePtr *int64
			if rVal, ok := ls["rate"]; ok && rVal != nil {
				if rf, err := strconv.ParseFloat(fmt.Sprintf("%v", rVal), 64); err == nil && rf > 0 {
					rp := int64(math.Round(rf * 100))
					ratePtr = &rp
				}
			}
			out, err := e.billing.AddLine(ctx, draft.ID, AddLineInput{
				ItemName: iName, Quantity: qtyStr, Unit: unit, RatePaise: ratePtr,
			})
			if err != nil {
				return nil, err
			}
			lastOut = out
		}
		updated, _ := e.repo.GetDocument(ctx, draft.ID)
		sess.HighlightLine = len(updated.Lines)
		reply := fmt.Sprintf("%s, %s %s @ %s, total %s.",
			lastOut.Line.ItemName, strings.TrimSuffix(lastOut.Line.Quantity, ".000"), lastOut.Line.Unit,
			domain.FormatINR(lastOut.Line.RatePaise), domain.FormatINR(updated.Totals.TotalPaise))
		v, _ := e.planner.Plan(ctx, sess, &updated, nil, nil)
		return e.finishTurn(ctx, sess, turnID, raw, norm, intentRes.Intent, intentRes.Slots, v, reply, reply, "speaking", modelName, sttMs, llmMs), nil

	case "set_rate":
		if draft == nil || len(draft.Lines) == 0 {
			return e.replyHome(ctx, sess, turnID, raw, norm, "set_rate", "No active items.", modelName, sttMs, llmMs)
		}
		sess.UndoStack = append(sess.UndoStack, *draft)
		ref := fmt.Sprintf("%v", intentRes.Slots["line_ref"])
		if ref == "" || ref == "<nil>" {
			ref = "last"
		}
		rf, _ := strconv.ParseFloat(fmt.Sprintf("%v", intentRes.Slots["rate"]), 64)
		rp := int64(math.Round(rf * 100))
		line, _, err := e.billing.UpdateLine(ctx, draft.ID, ref, nil, nil, &rp)
		if err != nil {
			return e.replyError(ctx, sess, turnID, raw, norm, "not_understood", "Line not found.", modelName, sttMs, llmMs)
		}
		updated, _ := e.repo.GetDocument(ctx, draft.ID)
		sess.HighlightLine = line.Position
		reply := fmt.Sprintf("%s rate updated to %s. Total %s.", line.ItemName, domain.FormatINR(rp), domain.FormatINR(updated.Totals.TotalPaise))
		v, _ := e.planner.Plan(ctx, sess, &updated, nil, nil)
		return e.finishTurn(ctx, sess, turnID, raw, norm, intentRes.Intent, intentRes.Slots, v, reply, reply, "speaking", modelName, sttMs, llmMs), nil

	case "finish_items":
		if draft == nil || len(draft.Lines) == 0 {
			return e.replyHome(ctx, sess, turnID, raw, norm, "finish_items", "Please add an item first.", modelName, sttMs, llmMs)
		}
		return e.proposeSave(ctx, sess, turnID)

	case "record_payment":
		amtFloat, _ := strconv.ParseFloat(fmt.Sprintf("%v", intentRes.Slots["amount"]), 64)
		amtPaise := int64(math.Round(amtFloat * 100))
		mode, _ := intentRes.Slots["mode"].(string)
		if mode == "" {
			mode = "cash"
		}
		if draft != nil {
			if amtPaise == 0 && (strings.Contains(norm, "poora") || strings.Contains(norm, "full") || strings.Contains(norm, "upi")) {
				amtPaise = draft.Totals.TotalPaise
			}
			sess.StagedPayment = &domain.StagedPayment{AmountPaise: amtPaise, Mode: mode}
			draft.Totals.PaidPaise = amtPaise
			shop, _ := e.repo.GetShop(ctx)
			domain.ComputeDocumentTotals(draft, shop.StateCode)
			saved, _ := e.repo.UpdateDocument(ctx, *draft)
			sess.State = domain.StateAWAITSaveConfirm
			pa := &domain.PendingAction{
				ID:        uuid.NewString(),
				Kind:      "save_invoice",
				Summary:   fmt.Sprintf("Save %s (%s %s, %s due)", domain.FormatINR(saved.Totals.TotalPaise), domain.FormatINR(amtPaise), mode, domain.FormatINR(saved.Totals.BalanceDuePaise)),
				ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
			}
			sess.PendingAction = pa
			v, _ := e.planner.Plan(ctx, sess, &saved, nil, nil)
			return e.finishTurn(ctx, sess, turnID, raw, norm, intentRes.Intent, intentRes.Slots, v, pa.Summary, pa.Summary, "speaking", modelName, sttMs, llmMs), nil
		}
		return e.replyHome(ctx, sess, turnID, raw, norm, "record_payment", "Please specify customer and amount.", modelName, sttMs, llmMs)

	case "confirm":
		return e.handleConfirm(ctx, sess, turnID, "")
	case "deny":
		return e.handleDeny(ctx, sess, turnID)
	case "undo":
		return e.handleUndo(ctx, sess, turnID)
	case "query_sales":
		period, _ := intentRes.Slots["period"].(string)
		if period == "" {
			period = "today"
		}
		rep, _ := e.repo.GetSalesSummary(ctx, period, "", "")
		v, _ := e.planner.Plan(ctx, sess, nil, nil, map[string]interface{}{
			"force_view": "sales_summary",
			"view_data":  map[string]interface{}{"period": rep.Period, "total": rep.TotalPaise, "bill_count": rep.BillCount, "series": rep.Series, "top_items": rep.TopItems},
		})
		reply := fmt.Sprintf("%s sales: %s (%d bills).", rep.Period, domain.FormatINR(rep.TotalPaise), rep.BillCount)
		return e.finishTurn(ctx, sess, turnID, raw, norm, "query_sales", nil, v, reply, reply, "speaking", modelName, sttMs, llmMs), nil
	}

	v, _ := e.planner.Plan(ctx, sess, draft, nil, map[string]interface{}{
		"force_view": "unsupported",
		"view_data": map[string]interface{}{
			"capabilities": []string{"Create bill", "Add items", "Record payment", "Check balance", "Sales report"},
		},
	})
	return e.finishTurn(ctx, sess, turnID, raw, norm, "unknown", nil, v, "Action not supported in offline mode.", "Action not supported in offline mode.", "speaking", modelName, sttMs, llmMs), nil
}

func (e *DialogueEngine) proposeSave(ctx context.Context, sess *domain.VoiceSession, turnID string) (*domain.TurnResponse, error) {
	if sess.DraftID == "" {
		return nil, domain.ErrNotFound
	}
	d, err := e.repo.GetDocument(ctx, sess.DraftID)
	if err != nil {
		return nil, err
	}
	sess.State = domain.StateAWAITSaveConfirm
	pa := &domain.PendingAction{
		ID:        uuid.NewString(),
		Kind:      "save_invoice",
		Summary:   fmt.Sprintf("Save bill %s?", domain.FormatINR(d.Totals.TotalPaise)),
		Payload:   map[string]interface{}{"doc_id": d.ID},
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}
	sess.PendingAction = pa
	v, _ := e.planner.Plan(ctx, sess, &d, nil, nil)
	return e.finishTurn(ctx, sess, turnID, "", "", "finish_items", nil, v, pa.Summary, pa.Summary, "speaking", "", 0, 0), nil
}

func (e *DialogueEngine) handleConfirm(ctx context.Context, sess *domain.VoiceSession, turnID, pendingID string) (*domain.TurnResponse, error) {
	if sess.PendingAction == nil {
		return e.replyHome(ctx, sess, turnID, "", "", "confirm", "Nothing pending to confirm.", "", 0, 0)
	}
	if pendingID != "" && pendingID != sess.PendingAction.ID {
		return e.replyError(ctx, sess, turnID, "", "", "not_understood", "Confirmation expired.", "", 0, 0)
	}
	pa := sess.PendingAction
	sess.PendingAction = nil

	switch pa.Kind {
	case "save_invoice":
		tok, _ := e.repo.MintConfirmationToken(ctx, "save_invoice", sess.DraftID, "")
		if err := e.repo.ValidateConfirmationToken(ctx, tok, "save_invoice", sess.DraftID, ""); err != nil {
			return nil, err
		}
		res, err := e.repo.SaveInvoice(ctx, sess.DraftID, sess.StagedPayment)
		if err != nil {
			return nil, err
		}
		sess.State = domain.StateIDLE
		sess.DraftID = ""
		sess.StagedPayment = nil
		sess.UndoStack = nil

		waURL := ""
		if share, err := e.billing.BuildWhatsAppShare(ctx, res.Document.ID); err == nil {
			waURL = share.WhatsAppURL
		}
		v, _ := e.planner.Plan(ctx, sess, nil, nil, map[string]interface{}{
			"force_view": "invoice_saved",
			"view_data": map[string]interface{}{
				"invoice_id":   res.Document.ID,
				"number":       res.Document.Number,
				"total_paise":  res.Document.Totals.TotalPaise,
				"due_paise":    res.Document.Totals.BalanceDuePaise,
				"whatsapp_url": waURL,
			},
		})
		reply := fmt.Sprintf("Saved %s (%s).", res.Document.Number, domain.FormatINR(res.Document.Totals.TotalPaise))
		return e.finishTurn(ctx, sess, turnID, "", "", "confirm", nil, v, reply, reply, "speaking", "", 0, 0), nil

	case "record_payment":
		pid, _ := pa.Payload["party_id"].(string)
		amt, _ := pa.Payload["amount_paise"].(int64)
		mode, _ := pa.Payload["mode"].(string)
		res, err := e.repo.RecordPayment(ctx, domain.Payment{PartyID: pid, AmountPaise: amt, Mode: mode})
		if err != nil {
			return nil, err
		}
		sess.State = domain.StateIDLE
		reply := fmt.Sprintf("Recorded %s (%s).", domain.FormatINR(res.Payment.AmountPaise), res.Payment.Mode)
		return e.replyHome(ctx, sess, turnID, "", "", "confirm", reply, "", 0, 0)
	}
	return e.replyHome(ctx, sess, turnID, "", "", "confirm", "Done.", "", 0, 0)
}

func (e *DialogueEngine) handleDeny(ctx context.Context, sess *domain.VoiceSession, turnID string) (*domain.TurnResponse, error) {
	sess.PendingAction = nil
	sess.ChoiceContext = nil
	if sess.DraftID != "" {
		sess.State = domain.StateCOLLECTINGItems
		if d, err := e.repo.GetDocument(ctx, sess.DraftID); err == nil {
			v, _ := e.planner.Plan(ctx, sess, &d, nil, nil)
			return e.finishTurn(ctx, sess, turnID, "", "", "deny", nil, v, "Cancelled. What would you like to change?", "Cancelled. What would you like to change?", "idle", "", 0, 0), nil
		}
	}
	sess.State = domain.StateIDLE
	return e.replyHome(ctx, sess, turnID, "", "", "deny", "Cancelled.", "", 0, 0)
}

func (e *DialogueEngine) handleSelect(ctx context.Context, sess *domain.VoiceSession, turnID, val string) (*domain.TurnResponse, error) {
	if sess.ChoiceContext == nil {
		return e.handleDeny(ctx, sess, turnID)
	}
	opts, _ := sess.ChoiceContext["options"].([]map[string]interface{})
	chosenID := val
	if idx, err := strconv.Atoi(val); err == nil && idx >= 1 && idx <= len(opts) {
		chosenID, _ = opts[idx-1]["id"].(string)
	}
	sess.ChoiceContext = nil

	p, err := e.repo.GetParty(ctx, chosenID)
	if err != nil {
		return e.handleDeny(ctx, sess, turnID)
	}
	doc, err := e.repo.CreateDocument(ctx, domain.Document{DocType: "invoice", Status: "draft", PartyID: p.ID, PlaceOfSupply: p.StateCode, SessionID: sess.ID})
	if err != nil {
		return nil, err
	}
	sess.DraftID = doc.ID
	sess.State = domain.StateCOLLECTINGItems
	v, _ := e.planner.Plan(ctx, sess, &doc, nil, nil)
	reply := fmt.Sprintf("%s selected.", p.Name)
	return e.finishTurn(ctx, sess, turnID, "", "", "select", nil, v, reply, reply, "speaking", "", 0, 0), nil
}

func (e *DialogueEngine) handleUndo(ctx context.Context, sess *domain.VoiceSession, turnID string) (*domain.TurnResponse, error) {
	if len(sess.UndoStack) == 0 {
		return e.handleDeny(ctx, sess, turnID)
	}
	prev := sess.UndoStack[len(sess.UndoStack)-1]
	sess.UndoStack = sess.UndoStack[:len(sess.UndoStack)-1]
	saved, err := e.repo.UpdateDocument(ctx, prev)
	if err != nil {
		return nil, err
	}
	v, _ := e.planner.Plan(ctx, sess, &saved, nil, nil)
	return e.finishTurn(ctx, sess, turnID, "", "", "undo", nil, v, "Undid last change.", "Undid last change.", "speaking", "", 0, 0), nil
}

func (e *DialogueEngine) replyHome(ctx context.Context, sess *domain.VoiceSession, turnID, raw, norm, intent, msg, model string, sttMs, llmMs int64) (*domain.TurnResponse, error) {
	home, _ := e.repo.GetHomeSummary(ctx)
	v, _ := e.planner.Plan(ctx, sess, nil, &home, nil)
	return e.finishTurn(ctx, sess, turnID, raw, norm, intent, nil, v, msg, msg, "speaking", model, sttMs, llmMs), nil
}

func (e *DialogueEngine) replyError(ctx context.Context, sess *domain.VoiceSession, turnID, raw, norm, kind, msg, model string, sttMs, llmMs int64) (*domain.TurnResponse, error) {
	sess.FailCount++
	sess.LastFailKind = kind
	v, _ := e.planner.Plan(ctx, sess, nil, nil, map[string]interface{}{
		"force_view": "error_banner",
		"view_data":  map[string]interface{}{"kind": kind, "message": msg, "candidate_intents": candidateIntentsIfRepeated(sess.FailCount)},
	})
	return e.finishTurn(ctx, sess, turnID, raw, norm, "error", nil, v, msg, msg, "idle", model, sttMs, llmMs), nil
}

func (e *DialogueEngine) finishTurn(ctx context.Context, sess *domain.VoiceSession, turnID, raw, norm, intent string, slots map[string]interface{}, v domain.View, disp, speech, mic, model string, sttMs, llmMs int64) *domain.TurnResponse {
	sess.LastSpeech = speech
	log.Printf("TIMING turn=%s intent=%s model=%s stt=%dms llm=%dms", turnID, intent, model, sttMs, llmMs)
	_ = e.repo.LogTurn(ctx, domain.VoiceTurnLog{
		TurnID: turnID, SessionID: sess.ID, TranscriptRaw: raw, TranscriptNorm: norm,
		Intent: intent, Reply: disp, Planner: e.planner.Name(), LLMModel: model,
		SttMs: sttMs, LlmMs: llmMs, CreatedAt: time.Now().UTC(),
	})
	return &domain.TurnResponse{
		TurnID: turnID, Transcript: raw, Normalized: norm, Intent: intent, Slots: slots,
		State: sess.State, PendingAction: sess.PendingAction, View: v,
		DisplayText: disp, SpeechText: speech, MicState: mic, Planner: e.planner.Name(), LLMModel: model,
		DemoMode: e.agent == nil || !e.agent.IsConfigured(),
	}
}

func extractLinesSlot(slots map[string]interface{}) []map[string]interface{} {
	if s, ok := slots["lines"].([]map[string]interface{}); ok {
		return s
	}
	var out []map[string]interface{}
	if rawSlice, ok := slots["lines"].([]interface{}); ok {
		for _, item := range rawSlice {
			if m, ok := item.(map[string]interface{}); ok {
				out = append(out, m)
			}
		}
	}
	return out
}
