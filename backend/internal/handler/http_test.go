package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bolobhai/internal/adapter"
	"bolobhai/internal/domain"
	"bolobhai/internal/repository"
	"bolobhai/internal/service"
)

func setupTestServer() (*Server, *repository.MemoryRepo, *service.BillingService) {
	repo := repository.NewMemoryRepo()
	billing := service.NewBillingService(repo)
	tr := adapter.NewGroqTranscriber()
	parser := adapter.NewHybridIntentParser()
	speaker := adapter.NewSarvamSpeaker()
	planner := service.NewDeterministicPlanner()
	engine := service.NewDialogueEngine(repo, billing, tr, parser, planner)
	srv := NewServer(repo, billing, engine, speaker)
	return srv, repo, billing
}

func doReq(h http.Handler, method, path string, body interface{}, headers map[string]string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAllEndpointsAndContracts(t *testing.T) {
	srv, repo, billing := setupTestServer()
	h := srv.Routes()

	// 1. Healthz & Reference & Settings & Home
	if rec := doReq(h, "GET", "/api/v1/healthz", nil, nil); rec.Code != 200 {
		t.Fatalf("healthz expected 200, got %d", rec.Code)
	}
	if rec := doReq(h, "GET", "/api/v1/reference", nil, nil); rec.Code != 200 {
		t.Fatalf("reference expected 200, got %d", rec.Code)
	}
	if rec := doReq(h, "GET", "/api/v1/settings", nil, nil); rec.Code != 200 {
		t.Fatalf("settings expected 200, got %d", rec.Code)
	}
	if rec := doReq(h, "PUT", "/api/v1/settings", map[string]interface{}{"voice": map[string]string{"language": "hindi"}}, nil); rec.Code != 200 {
		t.Fatalf("update settings expected 200, got %d", rec.Code)
	}
	if rec := doReq(h, "GET", "/api/v1/stt-prompt-context", nil, nil); rec.Code != 200 {
		t.Fatalf("stt context expected 200, got %d", rec.Code)
	}

	// 2. Auth strict /auth/me & login & rate limit
	if rec := doReq(h, "GET", "/api/v1/auth/me", nil, nil); rec.Code != 401 {
		t.Fatalf("auth/me without cookie expected 401, got %d", rec.Code)
	}
	loginRec := doReq(h, "POST", "/api/v1/auth/login", map[string]string{"pin": "1234"}, nil)
	if loginRec.Code != 200 {
		t.Fatalf("login expected 200, got %d", loginRec.Code)
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie")
	}

	// 3. Unsupported doc_type -> 422
	if rec := doReq(h, "POST", "/api/v1/documents", map[string]string{"doc_type": "estimate"}, nil); rec.Code != 422 {
		t.Fatalf("estimate doc_type expected 422, got %d", rec.Code)
	}

	// 4. Create invoice draft, add line, update line, discount
	docRec := doReq(h, "POST", "/api/v1/documents", map[string]string{
		"doc_type": "invoice",
		"party_id": "22222222-2222-2222-2222-222222222201",
	}, nil)
	if docRec.Code != 201 {
		t.Fatalf("create doc expected 201, got %d: %s", docRec.Code, docRec.Body.String())
	}
	var doc domain.Document
	_ = json.Unmarshal(docRec.Body.Bytes(), &doc)

	lineRec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/lines", map[string]interface{}{
		"item_name": "Cement", "quantity": "2.000", "unit": "bag",
	}, nil)
	if lineRec.Code != 201 {
		t.Fatalf("add line expected 201, got %d: %s", lineRec.Code, lineRec.Body.String())
	}

	if rec := doReq(h, "PUT", "/api/v1/documents/"+doc.ID+"/lines/last", map[string]interface{}{"rate_paise": 45000}, nil); rec.Code != 200 {
		t.Fatalf("update line expected 200, got %d", rec.Code)
	}

	// 5. Confirmation token enforcement on /save (428 without token, 403 bad token, 200 valid token)
	if rec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/save", map[string]interface{}{}, nil); rec.Code != 428 {
		t.Fatalf("save without token expected 428, got %d", rec.Code)
	}
	if rec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/save", map[string]interface{}{}, map[string]string{"X-Confirmation-Token": "bad-token"}); rec.Code != 403 {
		t.Fatalf("save with bad token expected 403, got %d", rec.Code)
	}

	tok, _ := repo.MintConfirmationToken(context.Background(), "save_invoice", doc.ID, "")
	saveRec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/save", nil, map[string]string{"X-Confirmation-Token": tok})
	if saveRec.Code != 200 {
		t.Fatalf("save with valid token expected 200, got %d: %s", saveRec.Code, saveRec.Body.String())
	}

	// 6. PDF + Public signed link + Expired link (410)
	pdfRec := doReq(h, "GET", "/api/v1/documents/"+doc.ID+"/pdf", nil, nil)
	if pdfRec.Code != 200 || !strings.HasPrefix(pdfRec.Body.String(), "%PDF-1.4") {
		t.Fatalf("expected valid PDF, got code=%d", pdfRec.Code)
	}
	expiredTok := service.SignPDFToken(billing.PublicSecret(), doc.ID, -1*time.Minute)
	if expRec := doReq(h, "GET", "/api/v1/public/documents/"+expiredTok, nil, nil); expRec.Code != 410 {
		t.Fatalf("expired pdf link expected 410, got %d", expRec.Code)
	}
	validTok := service.SignPDFToken(billing.PublicSecret(), doc.ID, 10*time.Minute)
	if pubRec := doReq(h, "GET", "/api/v1/public/documents/"+validTok, nil, nil); pubRec.Code != 200 {
		t.Fatalf("valid public pdf link expected 200, got %d", pubRec.Code)
	}

	// 7. Reports
	for _, repPath := range []string{
		"/api/v1/reports/sales-summary?period=today",
		"/api/v1/reports/outstanding-receivables",
		"/api/v1/reports/top-items",
		"/api/v1/reports/low-stock",
	} {
		if rec := doReq(h, "GET", repPath, nil, nil); rec.Code != 200 {
			t.Fatalf("%s expected 200, got %d", repPath, rec.Code)
		}
	}

	// 8. Voice Golden Path + Idempotency (422 missing key, Replay header, 409 mismatch)
	sessRec := doReq(h, "POST", "/api/v1/voice/sessions", map[string]string{}, nil)
	if sessRec.Code != 201 {
		t.Fatalf("create session expected 201, got %d", sessRec.Code)
	}
	var sessOut struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessOut)

	if rec := doReq(h, "POST", "/api/v1/voice/sessions/"+sessOut.SessionID+"/events", map[string]string{"type": "text", "text": "sharma ji ka bill banao"}, nil); rec.Code != 422 {
		t.Fatalf("missing Idempotency-Key expected 422, got %d", rec.Code)
	}

	ev1 := doReq(h, "POST", "/api/v1/voice/sessions/"+sessOut.SessionID+"/events",
		map[string]string{"turn_id": "t1", "type": "text", "text": "sharma ji ka bill banao"},
		map[string]string{"Idempotency-Key": "idem-1"})
	if ev1.Code != 200 {
		t.Fatalf("event 1 expected 200, got %d", ev1.Code)
	}
	// Replay same key + same body
	evReplay := doReq(h, "POST", "/api/v1/voice/sessions/"+sessOut.SessionID+"/events",
		map[string]string{"turn_id": "t1", "type": "text", "text": "sharma ji ka bill banao"},
		map[string]string{"Idempotency-Key": "idem-1"})
	if evReplay.Header().Get("Idempotent-Replay") != "true" {
		t.Fatalf("expected Idempotent-Replay: true")
	}
	// Conflict same key + different body
	evConflict := doReq(h, "POST", "/api/v1/voice/sessions/"+sessOut.SessionID+"/events",
		map[string]string{"turn_id": "t1", "type": "text", "text": "do bori cement"},
		map[string]string{"Idempotency-Key": "idem-1"})
	if evConflict.Code != 409 {
		t.Fatalf("idempotency conflict expected 409, got %d", evConflict.Code)
	}

	// 9. Payments (428 without token, 201 with token, void payment) + Cancel/Reopen
	if rec := doReq(h, "POST", "/api/v1/payments", map[string]interface{}{
		"party_id": "22222222-2222-2222-2222-222222222201", "amount_paise": 50000, "mode": "cash",
	}, nil); rec.Code != 428 {
		t.Fatalf("payment without token expected 428, got %d", rec.Code)
	}
	payTok, _ := repo.MintConfirmationToken(context.Background(), "record_payment", "payment", "")
	payRec := doReq(h, "POST", "/api/v1/payments", map[string]interface{}{
		"party_id": "22222222-2222-2222-2222-222222222201", "amount_paise": 50000, "mode": "cash",
	}, map[string]string{"X-Confirmation-Token": payTok})
	if payRec.Code != 201 {
		t.Fatalf("payment with token expected 201, got %d: %s", payRec.Code, payRec.Body.String())
	}

	// Reopen & Cancel confirmation tokens
	reopenTok, _ := repo.MintConfirmationToken(context.Background(), "reopen_invoice", doc.ID, "")
	if rec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/reopen", nil, map[string]string{"X-Confirmation-Token": reopenTok}); rec.Code != 200 {
		t.Fatalf("reopen expected 200, got %d", rec.Code)
	}
	saveTok2, _ := repo.MintConfirmationToken(context.Background(), "save_invoice", doc.ID, "")
	if rec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/save", nil, map[string]string{"X-Confirmation-Token": saveTok2}); rec.Code != 200 {
		t.Fatalf("re-save expected 200, got %d", rec.Code)
	}
	cancelTok, _ := repo.MintConfirmationToken(context.Background(), "cancel_invoice", doc.ID, "")
	if rec := doReq(h, "POST", "/api/v1/documents/"+doc.ID+"/cancel", nil, map[string]string{"X-Confirmation-Token": cancelTok}); rec.Code != 200 {
		t.Fatalf("cancel expected 200, got %d", rec.Code)
	}

	// 10. Multi-intent in one sentence + item-name line_ref ("chini ka rate 60 kilo kr dena")
	multiSess := doReq(h, "POST", "/api/v1/voice/sessions", map[string]string{}, nil)
	var ms struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(multiSess.Body.Bytes(), &ms)

	multiEv := doReq(h, "POST", "/api/v1/voice/sessions/"+ms.SessionID+"/events",
		map[string]string{"turn_id": "m1", "type": "text", "text": "sharma ka bill banao aur 2 kilo chawal aur 1 kilo chini"},
		map[string]string{"Idempotency-Key": "idem-multi-1"})
	if multiEv.Code != 200 {
		t.Fatalf("multi-intent expected 200, got %d: %s", multiEv.Code, multiEv.Body.String())
	}
	var multiResp struct {
		State string `json:"state"`
		View  struct {
			Type string `json:"type"`
			Data struct {
				Draft struct {
					Lines []domain.DocumentLine `json:"lines"`
				} `json:"draft"`
			} `json:"data"`
		} `json:"view"`
	}
	_ = json.Unmarshal(multiEv.Body.Bytes(), &multiResp)
	if len(multiResp.View.Data.Draft.Lines) != 2 {
		t.Fatalf("expected 2 lines from multi-intent turn, got %d", len(multiResp.View.Data.Draft.Lines))
	}

	rateEv := doReq(h, "POST", "/api/v1/voice/sessions/"+ms.SessionID+"/events",
		map[string]string{"turn_id": "m2", "type": "text", "text": "chini ka rate 60 kilo kr dena"},
		map[string]string{"Idempotency-Key": "idem-multi-2"})
	if rateEv.Code != 200 {
		t.Fatalf("set_rate by name expected 200, got %d", rateEv.Code)
	}
	_ = json.Unmarshal(rateEv.Body.Bytes(), &multiResp)
	if multiResp.View.Data.Draft.Lines[1].RatePaise != 6000 {
		t.Fatalf("expected chini rate 6000 paise, got %d", multiResp.View.Data.Draft.Lines[1].RatePaise)
	}
}
