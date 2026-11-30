package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bolobhai/internal/domain"
)

var ErrProviderUnavailable = errors.New("provider unavailable")

// SarvamTranscriber implements domain.Transcriber using Sarvam saaras:v4,
// falling back to Groq Whisper Turbo when SARVAM_API_KEY is unset.
type SarvamTranscriber struct {
	sarvamKey string
	groq      *GroqTranscriber
	client    *http.Client
}

func NewSarvamTranscriber() *SarvamTranscriber {
	return &SarvamTranscriber{
		sarvamKey: strings.TrimSpace(os.Getenv("SARVAM_API_KEY")),
		groq:      NewGroqTranscriber(),
		client:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *SarvamTranscriber) IsConfigured() bool {
	return s.sarvamKey != "" || s.groq.IsConfigured()
}

func (s *SarvamTranscriber) Transcribe(ctx context.Context, audio []byte, filename string, promptCtx string) (*domain.TranscribeResult, error) {
	if s.sarvamKey == "" {
		return s.groq.Transcribe(ctx, audio, filename, promptCtx)
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(audio); err != nil {
		return nil, err
	}
	_ = w.WriteField("model", "saaras:v4")
	_ = w.WriteField("language_code", "en-IN")
	_ = w.WriteField("mode", "transcribe")
	_ = w.WriteField("sample_rate", "16000")
	_ = w.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sarvam.ai/speech-to-text", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("api-subscription-key", s.sarvamKey)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("sarvam stt error %d: %s", resp.StatusCode, string(body))
	}
	var parsed struct {
		Transcript string `json:"transcript"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return &domain.TranscribeResult{
		Text:        parsed.Transcript,
		DurationSec: 1.0,
	}, nil
}

// GroqTranscriber implements domain.Transcriber.
type GroqTranscriber struct {
	apiKey string
	client *http.Client
}

func NewGroqTranscriber() *GroqTranscriber {
	return &GroqTranscriber{
		apiKey: strings.TrimSpace(os.Getenv("GROQ_API_KEY")),
		client: &http.Client{Timeout: 12 * time.Second},
	}
}

func (g *GroqTranscriber) IsConfigured() bool { return g.apiKey != "" }

func (g *GroqTranscriber) Transcribe(ctx context.Context, audio []byte, filename string, promptCtx string) (*domain.TranscribeResult, error) {
	if g.apiKey == "" {
		return nil, ErrProviderUnavailable
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(audio); err != nil {
		return nil, err
	}
	_ = w.WriteField("model", "whisper-large-v3-turbo")
	_ = w.WriteField("language", "hi")
	_ = w.WriteField("response_format", "verbose_json")
	if promptCtx != "" {
		_ = w.WriteField("prompt", promptCtx)
	}
	_ = w.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.groq.com/openai/v1/audio/transcriptions", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.apiKey)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("groq stt error %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Text     string  `json:"text"`
		Duration float64 `json:"duration"`
		Segments []struct {
			NoSpeechProb float64 `json:"no_speech_prob"`
			AvgLogprob   float64 `json:"avg_logprob"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	res := &domain.TranscribeResult{
		Text:        parsed.Text,
		DurationSec: parsed.Duration,
	}
	if len(parsed.Segments) > 0 {
		res.NoSpeechProb = parsed.Segments[0].NoSpeechProb
		res.AvgLogprob = parsed.Segments[0].AvgLogprob
	}
	return res, nil
}

// HybridIntentParser uses Sarvam DeepSeek V4.1 Flash (when SARVAM_API_KEY is set),
// Groq (when GROQ_API_KEY is set), and falls back to deterministic Hinglish parsing.
type HybridIntentParser struct {
	sarvamKey string
	apiKey    string
	client    *http.Client
}

func NewHybridIntentParser() *HybridIntentParser {
	return &HybridIntentParser{
		sarvamKey: strings.TrimSpace(os.Getenv("SARVAM_API_KEY")),
		apiKey:    strings.TrimSpace(os.Getenv("GROQ_API_KEY")),
		client:    &http.Client{Timeout: 12 * time.Second},
	}
}

func (p *HybridIntentParser) IsConfigured() bool { return p.sarvamKey != "" || p.apiKey != "" }

func (p *HybridIntentParser) ChatWithTools(ctx context.Context, messages []domain.ChatMessage, tools []domain.ToolDef) (*domain.AgentResponse, error) {
	if p.sarvamKey != "" {
		res, err := p.callChatTools(ctx, "https://api.sarvam.ai/v2/chat/completions", p.sarvamKey, "deepseekv4.1-flash-1017-interactive", messages, tools, true)
		if err == nil && (len(res.ToolCalls) > 0 || strings.TrimSpace(res.Content) != "") {
			return res, nil
		}
		if err != nil {
			log.Printf("WARN: sarvam llm failed: %v", err)
		}
	}
	if p.apiKey == "" {
		return nil, ErrProviderUnavailable
	}
	res, err := p.callChatTools(ctx, "https://api.groq.com/openai/v1/chat/completions", p.apiKey, "openai/gpt-oss-20b", messages, tools, false)
	if err == nil && (len(res.ToolCalls) > 0 || strings.TrimSpace(res.Content) != "") {
		return res, nil
	}
	res2, err2 := p.callChatTools(ctx, "https://api.groq.com/openai/v1/chat/completions", p.apiKey, "qwen/qwen3.8-27b", messages, tools, true)
	if err2 == nil {
		return res2, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, err2
}

func (p *HybridIntentParser) callChatTools(ctx context.Context, endpoint, key, model string, messages []domain.ChatMessage, tools []domain.ToolDef, disableReasoning bool) (*domain.AgentResponse, error) {
	payload := map[string]interface{}{
		"model":       model,
		"messages":    messages,
		"tools":       tools,
		"tool_choice": "auto",
		"temperature": 0,
	}
	if disableReasoning {
		payload["reasoning_effort"] = "none"
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("llm tools status %d: %s", resp.StatusCode, string(body))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content   string            `json:"content"`
				ToolCalls []domain.ToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Choices) == 0 {
		return nil, fmt.Errorf("invalid groq tools response")
	}
	msg := out.Choices[0].Message
	return &domain.AgentResponse{
		Content:   msg.Content,
		ToolCalls: msg.ToolCalls,
		Model:     model,
	}, nil
}

func (p *HybridIntentParser) Parse(ctx context.Context, normalized string, state domain.DialogueState, draftSummary string) (*domain.IntentResult, error) {
	if p.apiKey != "" {
		res, err := p.callGroq(ctx, "openai/gpt-oss-20b", normalized, state, draftSummary, false)
		if err == nil && isValidIntentResult(res) {
			return res, nil
		}
		// Fallback retry once on qwen/qwen3.8-27b
		res2, err2 := p.callGroq(ctx, "qwen/qwen3.8-27b", normalized, state, draftSummary, true)
		if err2 == nil && isValidIntentResult(res2) {
			return res2, nil
		}
	}
	return p.parseDeterministic(normalized, state), nil
}

func isValidIntentResult(r *domain.IntentResult) bool {
	if r == nil {
		return false
	}
	actions := r.NormalizedActions()
	return len(actions) > 0 && actions[0].Intent != "" && actions[0].Intent != "unknown"
}

func (p *HybridIntentParser) callGroq(ctx context.Context, model, normalized string, state domain.DialogueState, draftSummary string, qwen bool) (*domain.IntentResult, error) {
	sysPrompt := `You are BoloBhai NLU for an Indian retail shopkeeper speaking Hinglish.
Return ONLY valid JSON. Either:
- Single intent: {"intent":"...","slots":{...}}
- Multiple sequential intents in one sentence: {"actions":[{"intent":"...","slots":{...}}, ...]}

Allowed intents & slots:
- create_invoice {customer_name}
- add_line {lines:[{item_name,quantity,unit,rate?}]}
- set_rate {line_ref,rate} (line_ref can be item name like "chini", line number "2", or "last")
- set_quantity {line_ref,quantity,unit}
- remove_line {line_ref}
- set_discount {value,kind} (kind: "percent"|"flat"|"none")
- finish_items {}
- record_payment {customer_name?,amount,mode} (mode: "cash"|"upi")
- confirm {}, deny {}, select {value}, undo {}, repeat {}
- add_customer {name,phone?,state?}, add_item {name,rate,unit,gst_rate}
- edit_invoice {customer_name,which}, cancel_invoice {customer_name?,which}, show_invoice {number}
- discard_draft {}, query_item {item_name}, adjust_stock {item_name,delta,reason}
- send_reminder {customer_name}, query_balance {customer_name}
- query_sales {period}, query_outstanding {}, query_low_stock {}, query_top_items {period}
- clarify {question} (USE THIS whenever the user's request is valid for billing/customers/items/payments/reports, in Hindi/Devanagari or Hinglish, but missing required details — ask ONE short Hinglish question for the missing info)
- unknown {reason} (ONLY for out-of-scope requests like weather, jokes, or unsupported features)

Rules:
- Understand any Indian language (Hindi/Devanagari, Hinglish, Punjabi, Marathi, Tamil, English, etc.). Convert number words (aadha=0.5, paav=0.25, pauna=0.75, dedh=1.5, unnis=19, etc.) to numbers.
- Optionally include a short "reply" field in the SAME language the user spoke (never invent ₹ totals; Go fills exact amounts).
- If a user says "ek customer add karna hai" / "एक कस्टमर ऐड करना है", return add_customer{name:""} or clarify{question:"Naye customer ka naam kya hai?"}.
- If a user says "payment likhni hai" without amount/name, return clarify{question:"Kis customer se kitna paisa mila?"}.

Examples:
- "sharma ka bill banao aur 2 kg chawal daalo" -> {"actions":[{"intent":"create_invoice","slots":{"customer_name":"sharma"}},{"intent":"add_line","slots":{"lines":[{"item_name":"chawal","quantity":"2","unit":"kg"}]}}]}
- "chini ka rate 60 kg kr dena" -> {"intent":"set_rate","slots":{"line_ref":"chini","rate":60}}
- "एक कस्टमर ऐड करना है" -> {"intent":"add_customer","slots":{"name":""}}`

	userMsg := fmt.Sprintf("State: %s\nDraft: %s\nUtterance: %s", state, draftSummary, normalized)
	payload := map[string]interface{}{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": userMsg},
		},
		"temperature":     0,
		"response_format": map[string]string{"type": "json_object"},
	}
	if qwen {
		payload["reasoning_effort"] = "none"
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("groq llm status %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Choices) == 0 {
		return nil, fmt.Errorf("invalid llm response")
	}
	var res domain.IntentResult
	if err := json.Unmarshal([]byte(out.Choices[0].Message.Content), &res); err != nil {
		return nil, err
	}
	res.Model = model
	return &res, nil
}

var (
	reQtyItem = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(bag|kg|pcs|ltr|box)?\s*([a-zA-Z0-9\s]+)`)
	reAmount  = regexp.MustCompile(`(\d+(?:\.\d+)?)`)
)

func (p *HybridIntentParser) parseDeterministic(norm string, state domain.DialogueState) *domain.IntentResult {
	s := strings.TrimSpace(strings.ToLower(norm))
	// Split compound clauses like "sharma ka bill banao aur 2 kg chawal"
	clauses := splitClauses(s)
	if len(clauses) > 1 {
		var actions []domain.IntentAction
		for _, cl := range clauses {
			sub := p.parseSingleDeterministic(cl, state)
			if sub.Intent != "unknown" {
				actions = append(actions, domain.IntentAction{Intent: sub.Intent, Slots: sub.Slots})
				if sub.Intent == "create_invoice" {
					state = domain.StateCOLLECTINGItems
				}
			}
		}
		if len(actions) > 0 {
			return &domain.IntentResult{
				Intent:  actions[0].Intent,
				Slots:   actions[0].Slots,
				Actions: actions,
				Model:   "deterministic-fallback",
			}
		}
	}
	return p.parseSingleDeterministic(s, state)
}

func splitClauses(s string) []string {
	s = strings.ReplaceAll(s, ",", " aur ")
	raw := strings.Split(s, " aur ")
	var out []string
	for _, part := range raw {
		t := strings.TrimSpace(part)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (p *HybridIntentParser) parseSingleDeterministic(s string, state domain.DialogueState) *domain.IntentResult {
	res := &domain.IntentResult{
		Intent: "unknown",
		Slots:  map[string]interface{}{},
		Model:  "deterministic-fallback",
	}

	switch {
	case s == "haan" || s == "han" || s == "yes" || s == "ok" || s == "theek hai" || s == "kar do" || s == "haan hata do" || s == "save karo":
		if state == domain.StateCOLLECTINGItems && s == "save karo" {
			res.Intent = "finish_items"
			return res
		}
		res.Intent = "confirm"
		return res
	case s == "nahi" || s == "no" || s == "mat karo" || s == "inme se koi nahi":
		res.Intent = "deny"
		return res
	case s == "undo" || s == "wapas" || s == "last wala hatao":
		res.Intent = "undo"
		return res
	case s == "repeat" || s == "dobara bolo" || s == "phir se bolo":
		res.Intent = "repeat"
		return res
	case s == "bas" || s == "done" || s == "ho gaya" || s == "total batao":
		res.Intent = "finish_items"
		return res
	case state == domain.StateAWAITChoice && (s == "1" || s == "2" || s == "3" || s == "4" || s == "pahla" || s == "doosra" || s == "teesra"):
		val := s
		if s == "pahla" {
			val = "1"
		} else if s == "doosra" {
			val = "2"
		} else if s == "teesra" {
			val = "3"
		}
		res.Intent = "select"
		res.Slots["value"] = val
		return res
	case strings.Contains(s, "bill banao") || strings.Contains(s, "ka bill"):
		name := strings.ReplaceAll(s, "ka bill banao", "")
		name = strings.ReplaceAll(name, "bill banao", "")
		name = strings.ReplaceAll(name, "ka bill", "")
		res.Intent = "create_invoice"
		res.Slots["customer_name"] = strings.TrimSpace(name)
		return res
	case strings.Contains(s, "cancel") && strings.Contains(s, "bill"):
		name := strings.ReplaceAll(s, "ka bill cancel karo", "")
		name = strings.ReplaceAll(name, "bill cancel karo", "")
		name = strings.ReplaceAll(name, "cancel", "")
		res.Intent = "cancel_invoice"
		res.Slots["customer_name"] = strings.TrimSpace(name)
		res.Slots["which"] = "last"
		return res
	case strings.Contains(s, "badlo") || strings.Contains(s, "edit bill"):
		name := strings.ReplaceAll(s, "ka last bill badlo", "")
		name = strings.ReplaceAll(name, "last bill badlo", "")
		res.Intent = "edit_invoice"
		res.Slots["customer_name"] = strings.TrimSpace(name)
		res.Slots["which"] = "last"
		return res
	case strings.Contains(s, "reminder"):
		name := strings.ReplaceAll(s, "ko reminder bhejo", "")
		name = strings.ReplaceAll(name, "reminder bhejo", "")
		name = strings.ReplaceAll(name, "reminder", "")
		res.Intent = "send_reminder"
		res.Slots["customer_name"] = strings.TrimSpace(name)
		return res
	case strings.Contains(s, "kitna baaki") || strings.Contains(s, "balance"):
		name := strings.ReplaceAll(s, "ka kitna baaki hai", "")
		name = strings.ReplaceAll(name, "ka balance", "")
		name = strings.ReplaceAll(name, "kitna baaki hai", "")
		name = strings.TrimSpace(name)
		if name != "" {
			res.Intent = "query_balance"
			res.Slots["customer_name"] = name
			return res
		}
		res.Intent = "query_outstanding"
		return res
	case strings.Contains(s, "kiska paisa baaki") || strings.Contains(s, "outstanding"):
		res.Intent = "query_outstanding"
		return res
	case strings.Contains(s, "sabse zyada") || strings.Contains(s, "top item"):
		res.Intent = "query_top_items"
		res.Slots["period"] = "this_month"
		return res
	case strings.Contains(s, "kam hai") || strings.Contains(s, "low stock"):
		res.Intent = "query_low_stock"
		return res
	case strings.Contains(s, "sale"):
		period := "today"
		if strings.Contains(s, "mahine") || strings.Contains(s, "month") {
			period = "this_month"
		} else if strings.Contains(s, "hafte") || strings.Contains(s, "week") {
			period = "this_week"
		}
		res.Intent = "query_sales"
		res.Slots["period"] = period
		return res
	case strings.Contains(s, "cash") || strings.Contains(s, "upi") || strings.Contains(s, "udhaar") || strings.Contains(s, "diye"):
		mode := "cash"
		if strings.Contains(s, "upi") {
			mode = "upi"
		}
		amt := "0"
		if m := reAmount.FindStringSubmatch(s); len(m) > 1 {
			amt = m[1]
		}
		res.Intent = "record_payment"
		res.Slots["amount"] = amt
		res.Slots["mode"] = mode
		if idx := strings.Index(s, " ne "); idx > 0 {
			res.Slots["customer_name"] = strings.TrimSpace(s[:idx])
		}
		return res
	case strings.Contains(s, "discount"):
		if m := reAmount.FindStringSubmatch(s); len(m) > 1 {
			kind := "flat"
			if strings.Contains(s, "%") || strings.Contains(s, "percent") {
				kind = "percent"
			}
			res.Intent = "set_discount"
			res.Slots["value"] = m[1]
			res.Slots["kind"] = kind
			return res
		}
	case strings.Contains(s, "hatao") || strings.Contains(s, "hata do") || strings.Contains(s, "remove"):
		res.Intent = "remove_line"
		res.Slots["line_ref"] = "last"
		if m := reAmount.FindStringSubmatch(s); len(m) > 1 {
			res.Slots["line_ref"] = m[1]
		}
		return res
	case strings.Contains(s, "rate "):
		if m := reAmount.FindStringSubmatch(s); len(m) > 1 {
			ref := "last"
			if idx := strings.Index(s, "ka rate"); idx > 0 {
				cand := strings.TrimSpace(s[:idx])
				if cand != "" {
					ref = cand
				}
			}
			res.Intent = "set_rate"
			res.Slots["line_ref"] = ref
			res.Slots["rate"] = m[1]
			return res
		}
	}

	if m := reQtyItem.FindStringSubmatch(s); len(m) >= 4 {
		qty := m[1]
		unit := m[2]
		item := strings.TrimSpace(m[3])
		if _, err := strconv.ParseFloat(qty, 64); err == nil && item != "" {
			res.Intent = "add_line"
			res.Slots["lines"] = []map[string]interface{}{
				{"item_name": item, "quantity": qty, "unit": unit},
			}
			return res
		}
	}

	return res
}

// SarvamSpeaker implements domain.Speaker using Sarvam Bulbul TTS API.
type SarvamSpeaker struct {
	apiKey string
	client *http.Client
}

func NewSarvamSpeaker() *SarvamSpeaker {
	return &SarvamSpeaker{
		apiKey: strings.TrimSpace(os.Getenv("SARVAM_API_KEY")),
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (s *SarvamSpeaker) IsConfigured() bool { return s.apiKey != "" }

func (s *SarvamSpeaker) Speak(ctx context.Context, text string, voiceID string) ([]byte, error) {
	if s.apiKey == "" {
		return nil, ErrProviderUnavailable
	}
	if voiceID == "" || voiceID == "ishita" || voiceID == "ishita_enhi_companion" {
		voiceID = "shubh_enhi_ads"
	}
	payload := map[string]interface{}{
		"text":                 text,
		"target_language_code": "hi-IN",
		"speaker":              voiceID,
		"model":                "bulbul:v4-flash",
		"pace":                 1,
		"speech_sample_rate":   24000,
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sarvam.ai/text-to-speech/stream", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("api-subscription-key", s.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("ERROR: sarvam tts request failed: %v", err)
		return nil, ErrProviderUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("ERROR: sarvam tts status %d: %s", resp.StatusCode, string(body))
		return nil, ErrProviderUnavailable
	}
	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("ERROR: sarvam tts read body failed: %v", err)
		return nil, ErrProviderUnavailable
	}
	return audio, nil
}
