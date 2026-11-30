package domain

import "context"

// TranscribeResult holds STT output and quality metrics.
type TranscribeResult struct {
	Text         string
	NoSpeechProb float64
	AvgLogprob   float64
	DurationSec  float64
}

// IntentAction represents a single intent+slots step inside a turn.
type IntentAction struct {
	Intent string                 `json:"intent"`
	Slots  map[string]interface{} `json:"slots"`
	Reply  string                 `json:"reply,omitempty"`
}

// IntentResult holds structured NLU output (single intent or ordered multi-intent actions).
type IntentResult struct {
	Intent  string                 `json:"intent"`
	Slots   map[string]interface{} `json:"slots"`
	Reply   string                 `json:"reply,omitempty"`
	Actions []IntentAction         `json:"actions,omitempty"`
	Model   string                 `json:"-"`
}

// NormalizedActions returns an ordered slice of actions, falling back to the single Intent/Slots.
func (r *IntentResult) NormalizedActions() []IntentAction {
	if len(r.Actions) > 0 {
		return r.Actions
	}
	if r.Intent == "" {
		return nil
	}
	return []IntentAction{{Intent: r.Intent, Slots: r.Slots}}
}

// Transcriber Port (Whisper or fallback).
type Transcriber interface {
	Transcribe(ctx context.Context, audio []byte, filename string, promptCtx string) (*TranscribeResult, error)
	IsConfigured() bool
}

// IntentParser Port (Groq Llama 3.1 8B or deterministic fallback).
type IntentParser interface {
	Parse(ctx context.Context, normalized string, state DialogueState, draftSummary string) (*IntentResult, error)
	IsConfigured() bool
}

// Speaker Port (Sarvam TTS or fallback).
type Speaker interface {
	Speak(ctx context.Context, text string, voiceID string) ([]byte, error)
	IsConfigured() bool
}

// ToolDef defines an OpenAI-compatible function tool for the LLM agent.
type ToolDef struct {
	Type     string                 `json:"type"`
	Function map[string]interface{} `json:"function"`
}

// AgentResponse holds the LLM's tool calls or final text reply.
type AgentResponse struct {
	Content   string
	ToolCalls []ToolCall
	Model     string
}

// AgentClient Port for multi-step tool-calling LLM loop.
type AgentClient interface {
	IsConfigured() bool
	ChatWithTools(ctx context.Context, messages []ChatMessage, tools []ToolDef) (*AgentResponse, error)
}

// ViewPlanner Strategy interface (section 16.6).
type ViewPlanner interface {
	Name() string
	Plan(ctx context.Context, session *VoiceSession, draft *Document, home *HomeSummary, extra map[string]interface{}) (View, error)
}
