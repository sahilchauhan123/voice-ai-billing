package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bolobhai/internal/adapter"
	"bolobhai/internal/domain"
	"bolobhai/internal/service"
)

var gstinRegex = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z]{1}[1-9A-Z]{1}Z[0-9A-Z]{1}$`)

type Server struct {
	repo       domain.Repository
	billing    *service.BillingService
	engine     *service.DialogueEngine
	speaker    domain.Speaker
	pin        string
	secret     string
	strictAuth bool
	limiter    loginRateLimiter
}

func NewServer(repo domain.Repository, billing *service.BillingService, engine *service.DialogueEngine, speaker domain.Speaker) *Server {
	pin := strings.TrimSpace(os.Getenv("APP_PIN"))
	if pin == "" {
		pin = "1234"
	}
	sec := strings.TrimSpace(os.Getenv("SESSION_SECRET"))
	if sec == "" {
		sec = "bolobhai-dev-secret-2026"
	}
	strict := strings.EqualFold(strings.TrimSpace(os.Getenv("STRICT_AUTH")), "true")
	return &Server{
		repo:       repo,
		billing:    billing,
		engine:     engine,
		speaker:    speaker,
		pin:        pin,
		secret:     sec,
		strictAuth: strict,
	}
}

func (s *Server) SetStrictAuth(v bool) { s.strictAuth = v }

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// 1. Voice & Session APIs (7)
	mux.HandleFunc("POST /api/v1/voice/sessions", s.requireAuth(s.withIdempotency(false, s.handleCreateSession)))
	mux.HandleFunc("GET /api/v1/voice/sessions/{id}", s.requireAuth(s.handleGetSession))
	mux.HandleFunc("DELETE /api/v1/voice/sessions/{id}", s.requireAuth(s.withIdempotency(false, s.handleDeleteSession)))
	mux.HandleFunc("POST /api/v1/voice/turn", s.requireAuth(s.withIdempotency(true, s.handleVoiceTurn)))
	mux.HandleFunc("POST /api/v1/voice/sessions/{id}/events", s.requireAuth(s.withIdempotency(true, s.handleSessionEvent)))
	mux.HandleFunc("POST /api/v1/voice/speak", s.requireAuth(s.withIdempotency(false, s.handleSpeak)))
	mux.HandleFunc("GET /api/v1/voice/sessions/{id}/turns", s.requireAuth(s.handleListTurns))

	// 2. Authentication APIs (3)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.requireAuthStrict(s.handleMe))

	// 3. Settings & Home APIs (3)
	mux.HandleFunc("GET /api/v1/settings", s.requireAuth(s.handleGetSettings))
	mux.HandleFunc("PUT /api/v1/settings", s.requireAuth(s.withIdempotency(false, s.handleUpdateSettings)))
	mux.HandleFunc("GET /api/v1/home/summary", s.requireAuth(s.handleHomeSummary))

	// 4. Reference Data API (1)
	mux.HandleFunc("GET /api/v1/reference", s.requireAuth(s.handleReference))

	// 5. Document (Invoice) APIs (8)
	mux.HandleFunc("POST /api/v1/documents", s.requireAuth(s.withIdempotency(false, s.handleCreateDocument)))
	mux.HandleFunc("GET /api/v1/documents", s.requireAuth(s.handleListDocuments))
	mux.HandleFunc("GET /api/v1/documents/{id}", s.requireAuth(s.handleGetDocument))
	mux.HandleFunc("PUT /api/v1/documents/{id}", s.requireAuth(s.withIdempotency(false, s.handleUpdateDocument)))
	mux.HandleFunc("DELETE /api/v1/documents/{id}", s.requireAuth(s.withIdempotency(false, s.handleDeleteDocument)))
	mux.HandleFunc("POST /api/v1/documents/{id}/save", s.requireAuth(s.withIdempotency(false, s.requireConfirmation("save_invoice", func(r *http.Request) string { return r.PathValue("id") }, s.handleSaveDocument))))
	mux.HandleFunc("POST /api/v1/documents/{id}/cancel", s.requireAuth(s.withIdempotency(false, s.requireConfirmation("cancel_invoice", func(r *http.Request) string { return r.PathValue("id") }, s.handleCancelDocument))))
	mux.HandleFunc("POST /api/v1/documents/{id}/reopen", s.requireAuth(s.withIdempotency(false, s.requireConfirmation("reopen_invoice", func(r *http.Request) string { return r.PathValue("id") }, s.handleReopenDocument))))

	// 6. Line Item & Discount APIs (4)
	mux.HandleFunc("POST /api/v1/documents/{doc_id}/lines", s.requireAuth(s.withIdempotency(false, s.handleAddLine)))
	mux.HandleFunc("PUT /api/v1/documents/{doc_id}/lines/{ref}", s.requireAuth(s.withIdempotency(false, s.handleUpdateLine)))
	mux.HandleFunc("DELETE /api/v1/documents/{doc_id}/lines/{ref}", s.requireAuth(s.withIdempotency(false, s.handleDeleteLine)))
	mux.HandleFunc("PUT /api/v1/documents/{doc_id}/discount", s.requireAuth(s.withIdempotency(false, s.handleSetDiscount)))

	// 7. Customer (Party) APIs (7)
	mux.HandleFunc("POST /api/v1/parties", s.requireAuth(s.withIdempotency(false, s.handleCreateParty)))
	mux.HandleFunc("GET /api/v1/parties", s.requireAuth(s.handleListParties))
	mux.HandleFunc("GET /api/v1/parties/match", s.requireAuth(s.handleMatchParty))
	mux.HandleFunc("GET /api/v1/parties/{id}", s.requireAuth(s.handleGetParty))
	mux.HandleFunc("PUT /api/v1/parties/{id}", s.requireAuth(s.withIdempotency(false, s.handleUpdateParty)))
	mux.HandleFunc("GET /api/v1/parties/{id}/balance", s.requireAuth(s.handlePartyBalance))
	mux.HandleFunc("GET /api/v1/parties/{id}/ledger", s.requireAuth(s.handlePartyLedger))

	// 8. Item Catalog APIs (8)
	mux.HandleFunc("POST /api/v1/items", s.requireAuth(s.withIdempotency(false, s.handleCreateItem)))
	mux.HandleFunc("GET /api/v1/items", s.requireAuth(s.handleListItems))
	mux.HandleFunc("GET /api/v1/items/match", s.requireAuth(s.handleMatchItem))
	mux.HandleFunc("GET /api/v1/items/{id}", s.requireAuth(s.handleGetItem))
	mux.HandleFunc("PUT /api/v1/items/{id}", s.requireAuth(s.withIdempotency(false, s.handleUpdateItem)))
	mux.HandleFunc("POST /api/v1/items/{id}/aliases", s.requireAuth(s.withIdempotency(false, s.handleAddItemAlias)))
	mux.HandleFunc("DELETE /api/v1/items/{id}/aliases/{alias_id}", s.requireAuth(s.withIdempotency(false, s.handleDeleteItemAlias)))
	mux.HandleFunc("POST /api/v1/items/{id}/stock-adjustments", s.requireAuth(s.withIdempotency(false, s.handleAdjustStock)))

	// 9. Payment APIs (3)
	mux.HandleFunc("POST /api/v1/payments", s.requireAuth(s.withIdempotency(false, s.requireConfirmation("record_payment", func(r *http.Request) string { return "payment" }, s.handleRecordPayment))))
	mux.HandleFunc("GET /api/v1/payments", s.requireAuth(s.handleListPayments))
	mux.HandleFunc("DELETE /api/v1/payments/{id}", s.requireAuth(s.withIdempotency(false, s.requireConfirmation("void_payment", func(r *http.Request) string { return r.PathValue("id") }, s.handleVoidPayment))))

	// 10. Report APIs (4)
	mux.HandleFunc("GET /api/v1/reports/sales-summary", s.requireAuth(s.handleSalesSummary))
	mux.HandleFunc("GET /api/v1/reports/outstanding-receivables", s.requireAuth(s.handleOutstandingReceivables))
	mux.HandleFunc("GET /api/v1/reports/top-items", s.requireAuth(s.handleTopItems))
	mux.HandleFunc("GET /api/v1/reports/low-stock", s.requireAuth(s.handleLowStock))

	// 11. PDF, Sharing & Reminder APIs (4)
	mux.HandleFunc("GET /api/v1/documents/{id}/pdf", s.requireAuth(s.handleDocumentPDF))
	mux.HandleFunc("POST /api/v1/documents/{id}/share/whatsapp", s.requireAuth(s.withIdempotency(false, s.handleShareWhatsApp)))
	mux.HandleFunc("GET /api/v1/public/documents/{token}", s.handlePublicDocumentPDF)
	mux.HandleFunc("POST /api/v1/parties/{id}/reminder", s.requireAuth(s.withIdempotency(false, s.handlePartyReminder)))

	// 12. STT Context & Health APIs (2)
	mux.HandleFunc("GET /api/v1/stt-prompt-context", s.requireAuth(s.handleSTTContext))
	mux.HandleFunc("GET /api/v1/healthz", s.handleHealth)

	return withCORS(mux)
}

func parsePageParams(r *http.Request) (int, int) {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pp, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if p < 1 {
		p = 1
	}
	if pp < 1 || pp > 100 {
		pp = 20
	}
	return p, pp
}

// --- 12. Health & STT ---
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "db": s.repo.BackendKind()})
}

func (s *Server) handleSTTContext(w http.ResponseWriter, r *http.Request) {
	out, err := s.repo.GetSTTPromptContext(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- 2. Auth ---
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.limiter.IsLocked() {
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too Many Attempts", "Locked for 15 minutes")
		return
	}
	var body struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.PIN) != 4 {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "4-digit PIN is required")
		return
	}
	if body.PIN != s.pin {
		s.limiter.RecordFailure()
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Invalid PIN")
		return
	}
	s.limiter.Reset()
	shop, _ := s.repo.GetShop(r.Context())
	http.SetCookie(w, &http.Cookie{
		Name:     "bolobhai_session",
		Value:    signSessionCookie(s.secret, shop.ID),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"shop_id": shop.ID, "shop_name": shop.Name})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "bolobhai_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	shop, _ := s.repo.GetShop(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{"shop_id": shop.ID, "shop_name": shop.Name})
}

// --- 3. Settings & Home ---
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.repo.GetSettings(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var patch map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Invalid JSON", err.Error())
		return
	}
	if comp, ok := patch["company"].(map[string]interface{}); ok {
		if g, ok := comp["gstin"].(string); ok && g != "" && !gstinRegex.MatchString(g) {
			writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Invalid GSTIN format")
			return
		}
	}
	if voice, ok := patch["voice"].(map[string]interface{}); ok {
		if lang, ok := voice["language"].(string); ok && lang != "hinglish" && lang != "hindi" && lang != "english" {
			writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "language must be hinglish, hindi, or english")
			return
		}
	}
	updated, err := s.repo.UpdateSettings(r.Context(), patch)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleHomeSummary(w http.ResponseWriter, r *http.Request) {
	out, err := s.repo.GetHomeSummary(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- 4. Reference ---
func (s *Server) handleReference(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, domain.ReferenceData{
		GSTRatesBps:  []int32{0, 500, 1800, 4000},
		Units:        []string{"bag", "kg", "pcs", "ltr", "box", "mtr", "sqft"},
		PaymentModes: []string{"cash", "upi"},
		States: []domain.StateOption{
			{Code: "03", Name: "Punjab"},
			{Code: "06", Name: "Haryana"},
			{Code: "07", Name: "Delhi"},
			{Code: "09", Name: "Uttar Pradesh"},
			{Code: "24", Name: "Gujarat"},
			{Code: "27", Name: "Maharashtra"},
		},
	})
}

// --- 1. Voice & Sessions ---
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.repo.CreateSession(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	home, _ := s.repo.GetHomeSummary(r.Context())
	demoMode := !s.engine.IsConfigured()
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"session_id": sess.ID,
		"state":      sess.State,
		"view":       domain.View{V: 1, Type: "home", Data: home},
		"demo_mode":  demoMode,
	})
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.repo.GetSession(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	home, _ := s.repo.GetHomeSummary(r.Context())
	var draft *domain.Document
	if sess.DraftID != "" {
		if d, err := s.repo.GetDocument(r.Context(), sess.DraftID); err == nil {
			draft = &d
		}
	}
	planner := service.NewDeterministicPlanner()
	v, _ := planner.Plan(r.Context(), sess, draft, &home, nil)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"session_id":     sess.ID,
		"state":          sess.State,
		"draft_id":       sess.DraftID,
		"pending_action": sess.PendingAction,
		"view":           v,
		"last_activity":  sess.LastActivity,
	})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.DeleteSession(r.Context(), r.PathValue("id")); err != nil {
		mapDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleVoiceTurn(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	sessionID := r.FormValue("session_id")
	turnID := r.FormValue("turn_id")
	file, hdr, err := r.FormFile("audio")
	if err != nil || sessionID == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "audio and session_id are required")
		return
	}
	defer file.Close()
	audioBytes, _ := io.ReadAll(file)

	resp, err := s.engine.HandleAudioTurn(r.Context(), sessionID, turnID, audioBytes, hdr.Filename)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSessionEvent(w http.ResponseWriter, r *http.Request) {
	var req domain.EventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	resp, err := s.engine.HandleEvent(r.Context(), r.PathValue("id"), req)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSpeak(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SpeechText string `json:"speech_text"`
		VoiceID    string `json:"voice_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SpeechText) == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "speech_text is required")
		return
	}
	t0 := time.Now()
	audio, err := s.speaker.Speak(r.Context(), req.SpeechText, req.VoiceID)
	log.Printf("TIMING tts=%dms bytes=%d err=%v", time.Since(t0).Milliseconds(), len(audio), err)
	if err != nil {
		if errors.Is(err, adapter.ErrProviderUnavailable) {
			writeProblem(w, http.StatusServiceUnavailable, "provider_unavailable", "TTS Unavailable", "SARVAM_API_KEY not set or provider unavailable")
			return
		}
		writeProblem(w, http.StatusServiceUnavailable, "provider_unavailable", "TTS Unavailable", err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(audio)
}

func (s *Server) handleListTurns(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	turns, err := s.repo.ListTurns(r.Context(), r.PathValue("id"), limit)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": turns})
}

// --- 5. Documents ---
func (s *Server) handleCreateDocument(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DocType   string `json:"doc_type"`
		PartyID   string `json:"party_id"`
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	if body.DocType == "" {
		body.DocType = "invoice"
	}
	if body.DocType != "invoice" {
		writeProblem(w, http.StatusUnprocessableEntity, "unsupported_doc_type", "Unsupported Document Type", "Only doc_type 'invoice' is supported in prototype")
		return
	}
	var place string
	if body.PartyID != "" {
		p, err := s.repo.GetParty(r.Context(), body.PartyID)
		if err != nil {
			mapDomainError(w, err)
			return
		}
		place = p.StateCode
	}
	created, err := s.repo.CreateDocument(r.Context(), domain.Document{
		DocType: "invoice", Status: "draft", PartyID: body.PartyID, SessionID: body.SessionID, PlaceOfSupply: place,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	page, perPage := parsePageParams(r)
	q := r.URL.Query()
	docs, total, err := s.repo.ListDocuments(r.Context(), domain.DocumentFilter{
		Status:   q.Get("status"),
		PartyID:  q.Get("party_id"),
		DateFrom: q.Get("date_from"),
		DateTo:   q.Get("date_to"),
		Search:   q.Get("search"),
		SortDesc: q.Get("sort_order") != "asc",
		Page:     page,
		PerPage:  perPage,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": docs, "page": page, "per_page": perPage, "total": total})
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.repo.GetDocument(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleUpdateDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.repo.GetDocument(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	if doc.Status != "draft" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Only draft documents can be edited")
		return
	}
	var body struct {
		PartyID       *string `json:"party_id"`
		DocDate       *string `json:"doc_date"`
		DueDate       *string `json:"due_date"`
		PlaceOfSupply *string `json:"place_of_supply"`
		Notes         *string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	if body.PartyID != nil {
		p, err := s.repo.GetParty(r.Context(), *body.PartyID)
		if err != nil {
			mapDomainError(w, err)
			return
		}
		doc.PartyID = p.ID
		if doc.PlaceOfSupply == "" {
			doc.PlaceOfSupply = p.StateCode
		}
	}
	if body.DocDate != nil {
		doc.DocDate = *body.DocDate
	}
	if body.DueDate != nil {
		doc.DueDate = *body.DueDate
	}
	if body.PlaceOfSupply != nil {
		doc.PlaceOfSupply = *body.PlaceOfSupply
	}
	if body.Notes != nil {
		doc.Notes = *body.Notes
	}
	shop, _ := s.repo.GetShop(r.Context())
	domain.ComputeDocumentTotals(&doc, shop.StateCode)
	updated, err := s.repo.UpdateDocument(r.Context(), doc)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.DeleteDocument(r.Context(), r.PathValue("id")); err != nil {
		mapDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSaveDocument(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Payment *domain.StagedPayment `json:"payment"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Payment != nil {
		if body.Payment.AmountPaise < 0 || (body.Payment.Mode != "" && body.Payment.Mode != "cash" && body.Payment.Mode != "upi") {
			writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Invalid payment mode or amount")
			return
		}
	}
	res, err := s.repo.SaveInvoice(r.Context(), r.PathValue("id"), body.Payment)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCancelDocument(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	doc, err := s.repo.CancelInvoice(r.Context(), r.PathValue("id"), body.Reason)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleReopenDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.repo.ReopenInvoice(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// --- 6. Lines & Discount ---
func (s *Server) handleAddLine(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ItemID    string `json:"item_id"`
		ItemName  string `json:"item_name"`
		Quantity  string `json:"quantity"`
		Unit      string `json:"unit"`
		RatePaise *int64 `json:"rate_paise"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	out, err := s.billing.AddLine(r.Context(), r.PathValue("doc_id"), service.AddLineInput{
		ItemID: body.ItemID, ItemName: body.ItemName, Quantity: body.Quantity, Unit: body.Unit, RatePaise: body.RatePaise,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) handleUpdateLine(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Quantity  *string `json:"quantity"`
		Unit      *string `json:"unit"`
		RatePaise *int64  `json:"rate_paise"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	line, totals, err := s.billing.UpdateLine(r.Context(), r.PathValue("doc_id"), r.PathValue("ref"), body.Quantity, body.Unit, body.RatePaise)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"line": line, "totals": totals})
}

func (s *Server) handleDeleteLine(w http.ResponseWriter, r *http.Request) {
	totals, err := s.billing.RemoveLine(r.Context(), r.PathValue("doc_id"), r.PathValue("ref"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"totals": totals})
}

func (s *Server) handleSetDiscount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Type       string `json:"type"`
		ValueBps   int64  `json:"value_bps"`
		ValuePaise int64  `json:"value_paise"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	val := body.ValuePaise
	if body.Type == "percent" {
		val = body.ValueBps
	}
	totals, err := s.billing.SetDiscount(r.Context(), r.PathValue("doc_id"), body.Type, val)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"totals": totals})
}

// --- 7. Parties ---
func (s *Server) handleCreateParty(w http.ResponseWriter, r *http.Request) {
	var p domain.Party
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || strings.TrimSpace(p.Name) == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "name is required")
		return
	}
	if p.GSTIN != "" && !gstinRegex.MatchString(p.GSTIN) {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Invalid GSTIN")
		return
	}
	created, err := s.repo.CreateParty(r.Context(), p)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListParties(w http.ResponseWriter, r *http.Request) {
	page, perPage := parsePageParams(r)
	q := r.URL.Query()
	list, total, err := s.repo.ListParties(r.Context(), domain.PartyFilter{
		Search:     q.Get("search"),
		HasBalance: q.Get("has_balance") == "true",
		Page:       page,
		PerPage:    perPage,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": list, "page": page, "per_page": perPage, "total": total})
}

func (s *Server) handleGetParty(w http.ResponseWriter, r *http.Request) {
	p, err := s.repo.GetParty(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateParty(w http.ResponseWriter, r *http.Request) {
	var patch map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	if g, ok := patch["gstin"].(string); ok && g != "" && !gstinRegex.MatchString(g) {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "Invalid GSTIN")
		return
	}
	updated, err := s.repo.UpdateParty(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handlePartyBalance(w http.ResponseWriter, r *http.Request) {
	p, err := s.repo.GetParty(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"party_id":      p.ID,
		"name":          p.Name,
		"balance_paise": p.BalancePaise,
		"direction":     "receivable",
	})
}

func (s *Server) handlePartyLedger(w http.ResponseWriter, r *http.Request) {
	page, perPage := parsePageParams(r)
	q := r.URL.Query()
	entries, total, err := s.repo.GetPartyLedger(r.Context(), r.PathValue("id"), q.Get("date_from"), q.Get("date_to"), page, perPage)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": entries, "page": page, "per_page": perPage, "total": total})
}

func (s *Server) handleMatchParty(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 5
	}
	matches, err := s.repo.MatchParty(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": matches})
}

// --- 8. Items ---
func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name              string   `json:"name"`
		Unit              string   `json:"unit"`
		DefaultRatePaise  int64    `json:"default_rate_paise"`
		GSTRateBps        int32    `json:"gst_rate_bps"`
		HSNSAC            string   `json:"hsn_sac"`
		StockQty          string   `json:"stock_qty"`
		LowStockThreshold string   `json:"low_stock_threshold"`
		Aliases           []string `json:"aliases"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Unit) == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "name and unit are required")
		return
	}
	created, err := s.repo.CreateItem(r.Context(), domain.Item{
		Name: body.Name, Unit: body.Unit, DefaultRatePaise: body.DefaultRatePaise,
		GSTRateBps: body.GSTRateBps, HSNSAC: body.HSNSAC, StockQty: body.StockQty, LowStockThreshold: body.LowStockThreshold,
	}, body.Aliases)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	page, perPage := parsePageParams(r)
	q := r.URL.Query()
	list, total, err := s.repo.ListItems(r.Context(), domain.ItemFilter{
		Search:   q.Get("search"),
		LowStock: q.Get("low_stock") == "true",
		Page:     page,
		PerPage:  perPage,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": list, "page": page, "per_page": perPage, "total": total})
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.repo.GetItem(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	var patch map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", err.Error())
		return
	}
	updated, err := s.repo.UpdateItem(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleMatchItem(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 5
	}
	matches, err := s.repo.MatchItem(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": matches})
}

func (s *Server) handleAddItemAlias(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Alias string `json:"alias"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Alias) == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "alias is required")
		return
	}
	al, err := s.repo.AddItemAlias(r.Context(), r.PathValue("id"), body.Alias)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, al)
}

func (s *Server) handleDeleteItemAlias(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.DeleteItemAlias(r.Context(), r.PathValue("id"), r.PathValue("alias_id")); err != nil {
		mapDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdjustStock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Delta  string `json:"delta"`
		Reason string `json:"reason"`
		Notes  string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Delta == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "delta and valid reason are required")
		return
	}
	if body.Reason != "opening" && body.Reason != "correction" && body.Reason != "damaged" {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "reason must be opening, correction, or damaged")
		return
	}
	nextQty, err := s.repo.AdjustStock(r.Context(), r.PathValue("id"), body.Delta, body.Reason, body.Notes)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"item_id": r.PathValue("id"), "stock_qty": nextQty})
}

// --- 9. Payments ---
func (s *Server) handleRecordPayment(w http.ResponseWriter, r *http.Request) {
	var body domain.Payment
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.PartyID == "" || body.AmountPaise <= 0 || (body.Mode != "cash" && body.Mode != "upi") {
		writeProblem(w, http.StatusUnprocessableEntity, "validation_failed", "Validation Failed", "party_id, positive amount_paise, and mode (cash|upi) required")
		return
	}
	res, err := s.repo.RecordPayment(r.Context(), body)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleListPayments(w http.ResponseWriter, r *http.Request) {
	page, perPage := parsePageParams(r)
	q := r.URL.Query()
	list, total, err := s.repo.ListPayments(r.Context(), domain.PaymentFilter{
		PartyID:   q.Get("party_id"),
		InvoiceID: q.Get("invoice_id"),
		DateFrom:  q.Get("date_from"),
		DateTo:    q.Get("date_to"),
		Page:      page,
		PerPage:   perPage,
	})
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"data": list, "page": page, "per_page": perPage, "total": total})
}

func (s *Server) handleVoidPayment(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.VoidPayment(r.Context(), r.PathValue("id")); err != nil {
		mapDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- 10. Reports ---
func (s *Server) handleSalesSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rep, err := s.repo.GetSalesSummary(r.Context(), q.Get("period"), q.Get("date_from"), q.Get("date_to"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleOutstandingReceivables(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rep, err := s.repo.GetOutstandingReceivables(r.Context(), limit)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleTopItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := s.repo.GetTopItems(r.Context(), q.Get("period"), q.Get("sort_by"), limit)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"rows": rows})
}

func (s *Server) handleLowStock(w http.ResponseWriter, r *http.Request) {
	rows, err := s.repo.GetLowStock(r.Context())
	if err != nil {
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"rows": rows})
}

// --- 11. PDF, Sharing & Reminders ---
func (s *Server) handleDocumentPDF(w http.ResponseWriter, r *http.Request) {
	doc, err := s.repo.GetDocument(r.Context(), r.PathValue("id"))
	if err != nil {
		mapDomainError(w, err)
		return
	}
	shop, _ := s.repo.GetShop(r.Context())
	pdfBytes := service.GenerateInvoicePDF(shop, doc)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="invoice-%s.pdf"`, doc.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

func (s *Server) handleShareWhatsApp(w http.ResponseWriter, r *http.Request) {
	res, err := s.billing.BuildWhatsAppShare(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, service.ErrPhoneRequired) {
			writeProblem(w, http.StatusUnprocessableEntity, "phone_required", "Phone Required", "Customer phone number is required to share on WhatsApp")
			return
		}
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePublicDocumentPDF(w http.ResponseWriter, r *http.Request) {
	docID, expired, err := service.VerifyPDFToken(s.billing.PublicSecret(), r.PathValue("token"))
	if err != nil {
		if expired {
			writeProblem(w, http.StatusGone, "link_expired", "Link Expired", "Signed PDF link has expired")
			return
		}
		writeProblem(w, http.StatusNotFound, "not_found", "Not Found", "Invalid document token")
		return
	}
	doc, err := s.repo.GetDocument(r.Context(), docID)
	if err != nil {
		mapDomainError(w, err)
		return
	}
	shop, _ := s.repo.GetShop(r.Context())
	pdfBytes := service.GenerateInvoicePDF(shop, doc)
	w.Header().Set("Content-Type", "application/pdf")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

func (s *Server) handlePartyReminder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tone string `json:"tone"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	res, err := s.billing.BuildPaymentReminder(r.Context(), r.PathValue("id"), body.Tone)
	if err != nil {
		if errors.Is(err, service.ErrPhoneRequired) {
			writeProblem(w, http.StatusUnprocessableEntity, "phone_required", "Phone Required", "Customer phone number is required for reminder")
			return
		}
		mapDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
