package domain

import "time"

// DialogueState represents the server-owned state machine states.
type DialogueState string

const (
	StateIDLE                 DialogueState = "IDLE"
	StateAWAITCustomer        DialogueState = "AWAIT_CUSTOMER"
	StateCOLLECTINGItems      DialogueState = "COLLECTING_ITEMS"
	StateAWAITSlot            DialogueState = "AWAIT_SLOT"
	StateAWAITChoice          DialogueState = "AWAIT_CHOICE"
	StateAWAITRateConfirm     DialogueState = "AWAIT_RATE_CONFIRM"
	StateAWAITPayment         DialogueState = "AWAIT_PAYMENT"
	StateAWAITSaveConfirm     DialogueState = "AWAIT_SAVE_CONFIRM"
	StateAWAITDestructiveConf DialogueState = "AWAIT_DESTRUCTIVE_CONFIRM"
	StateAWAITMasterConfirm   DialogueState = "AWAIT_MASTER_CONFIRM"
)

type Shop struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	GSTIN     string `json:"gstin"`
	StateCode string `json:"state_code"`
	Address   string `json:"address"`
	Phone     string `json:"phone"`
}

type CompanySettings struct {
	Name      string `json:"name"`
	GSTIN     string `json:"gstin"`
	StateCode string `json:"state_code"`
	Address   string `json:"address"`
	Phone     string `json:"phone"`
}

type DocumentSettings struct {
	FinancialYearStartMonth int    `json:"financial_year_start_month"`
	DefaultNotes            string `json:"default_notes"`
	PricesIncludeTax        bool   `json:"prices_include_tax"`
	AutoRoundOff            bool   `json:"auto_round_off"`
}

type InventorySettings struct {
	NegativeStockAllowed bool `json:"negative_stock_allowed"`
	LowStockAlerts       bool `json:"low_stock_alerts"`
}

type VoiceSettings struct {
	Language          string  `json:"language"`
	VoiceID           string  `json:"voice_id"`
	SpeechSpeed       float64 `json:"speech_speed"`
	AutoStopSilenceMs int     `json:"auto_stop_silence_ms"`
	MaxRecordingMs    int     `json:"max_recording_ms"`
}

type ReminderSettings struct {
	MessageTone string `json:"message_tone"`
}

type Settings struct {
	Company   CompanySettings   `json:"company"`
	Document  DocumentSettings  `json:"document"`
	Inventory InventorySettings `json:"inventory"`
	Voice     VoiceSettings     `json:"voice"`
	Reminders ReminderSettings  `json:"reminders"`
}

type StateOption struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type ReferenceData struct {
	GSTRatesBps  []int32       `json:"gst_rates_bps"`
	States       []StateOption `json:"states"`
	Units        []string      `json:"units"`
	PaymentModes []string      `json:"payment_modes"`
}

type Party struct {
	ID              string  `json:"id"`
	ShopID          string  `json:"shop_id"`
	Name            string  `json:"name"`
	Phone           string  `json:"phone,omitempty"`
	GSTIN           string  `json:"gstin,omitempty"`
	StateCode       string  `json:"state_code,omitempty"`
	Address         string  `json:"address,omitempty"`
	BalancePaise    int64   `json:"balance_paise"`
	AdvancePaise    int64   `json:"advance_paise"`
	LastInvoiceDate *string `json:"last_invoice_date,omitempty"`
	LastRemindedAt  *string `json:"last_reminded_at,omitempty"`
}

type PartyMatch struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Score        float64 `json:"score"`
	Phone        string  `json:"phone,omitempty"`
	BalancePaise int64   `json:"balance_paise"`
}

type LedgerEntry struct {
	Date         string `json:"date"`
	Type         string `json:"type"` // invoice, payment, cancel
	Ref          string `json:"ref"`
	DebitPaise   int64  `json:"debit_paise"`
	CreditPaise  int64  `json:"credit_paise"`
	BalancePaise int64  `json:"balance_paise"`
}

type ItemAlias struct {
	ID     string `json:"id"`
	ItemID string `json:"item_id,omitempty"`
	Alias  string `json:"alias"`
}

type Item struct {
	ID                string      `json:"id"`
	ShopID            string      `json:"shop_id"`
	Name              string      `json:"name"`
	Unit              string      `json:"unit"`
	DefaultRatePaise  int64       `json:"default_rate_paise"`
	GSTRateBps        int32       `json:"gst_rate_bps"`
	HSNSAC            string      `json:"hsn_sac,omitempty"`
	StockQty          string      `json:"stock_qty"`
	LowStockThreshold string      `json:"low_stock_threshold"`
	Aliases           []ItemAlias `json:"aliases,omitempty"`
}

type ItemMatch struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Score      float64 `json:"score"`
	Unit       string  `json:"unit"`
	RatePaise  int64   `json:"rate_paise"`
	StockQty   string  `json:"stock_qty"`
	GSTRateBps int32   `json:"gst_rate_bps"`
}

type DocumentLine struct {
	ID           string `json:"id"`
	DocumentID   string `json:"document_id"`
	Position     int    `json:"position"`
	ItemID       string `json:"item_id,omitempty"`
	ItemName     string `json:"item_name"`
	Quantity     string `json:"quantity"`
	Unit         string `json:"unit"`
	RatePaise    int64  `json:"rate_paise"`
	GSTRateBps   int32  `json:"gst_rate_bps"`
	TaxablePaise int64  `json:"taxable_paise"`
	CGSTPaise    int64  `json:"cgst_paise"`
	SGSTPaise    int64  `json:"sgst_paise"`
	IGSTPaise    int64  `json:"igst_paise"`
	AmountPaise  int64  `json:"amount_paise"`
}

type Totals struct {
	SubtotalPaise   int64 `json:"subtotal_paise"`
	DiscountPaise   int64 `json:"discount_paise"`
	TaxablePaise    int64 `json:"taxable_paise"`
	CGSTPaise       int64 `json:"cgst_paise"`
	SGSTPaise       int64 `json:"sgst_paise"`
	IGSTPaise       int64 `json:"igst_paise"`
	RoundOffPaise   int64 `json:"round_off_paise"`
	TotalPaise      int64 `json:"total_paise"`
	PaidPaise       int64 `json:"paid_paise"`
	BalanceDuePaise int64 `json:"balance_due_paise"`
}

type Document struct {
	ID            string         `json:"id"`
	ShopID        string         `json:"shop_id"`
	SessionID     string         `json:"session_id,omitempty"`
	DocType       string         `json:"doc_type"`
	Status        string         `json:"status"` // draft, saved, cancelled
	Number        string         `json:"number,omitempty"`
	PartyID       string         `json:"party_id,omitempty"`
	Party         *Party         `json:"party,omitempty"`
	DocDate       string         `json:"doc_date"`
	DueDate       string         `json:"due_date,omitempty"`
	PlaceOfSupply string         `json:"place_of_supply,omitempty"`
	Notes         string         `json:"notes,omitempty"`
	CancelReason  string         `json:"cancel_reason,omitempty"`
	DiscountType  string         `json:"discount_type,omitempty"` // none, percent, flat
	DiscountValue int64          `json:"discount_value"`
	Lines         []DocumentLine `json:"lines"`
	Totals        Totals         `json:"totals"`
	Version       int            `json:"version"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type StockWarning struct {
	Code     string `json:"code"`
	ItemID   string `json:"item_id"`
	ItemName string `json:"item_name,omitempty"`
	StockQty string `json:"stock_qty"`
}

type SaveInvoiceResult struct {
	Document      Document       `json:"document"`
	StockWarnings []StockWarning `json:"stock_warnings"`
	BalancePaise  int64          `json:"balance_paise"`
}

type Payment struct {
	ID          string    `json:"id"`
	ShopID      string    `json:"shop_id"`
	PartyID     string    `json:"party_id"`
	InvoiceID   string    `json:"invoice_id,omitempty"`
	AmountPaise int64     `json:"amount_paise"`
	Mode        string    `json:"mode"` // cash, upi
	PaymentDate string    `json:"payment_date"`
	Notes       string    `json:"notes,omitempty"`
	Voided      bool      `json:"voided,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type PaymentAllocation struct {
	InvoiceID    string `json:"invoice_id"`
	Number       string `json:"number"`
	AppliedPaise int64  `json:"applied_paise"`
}

type RecordPaymentResult struct {
	Payment      Payment             `json:"payment"`
	Settled      []PaymentAllocation `json:"settled"`
	AdvancePaise int64               `json:"advance_paise"`
}

type PendingAction struct {
	ID        string                 `json:"id"`
	Kind      string                 `json:"kind"`
	Summary   string                 `json:"summary"`
	Payload   map[string]interface{} `json:"-"`
	ExpiresAt time.Time              `json:"expires_at"`
}

type StagedPayment struct {
	AmountPaise int64  `json:"amount_paise"`
	Mode        string `json:"mode"`
}

type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function ToolCallFunction `json:"function"`
}

type ChatMessage struct {
	Role       string     `json:"role"` // system, user, assistant, tool
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type VoiceSession struct {
	ID            string                 `json:"session_id"`
	ShopID        string                 `json:"shop_id"`
	State         DialogueState          `json:"state"`
	PrevState     DialogueState          `json:"-"`
	DraftID       string                 `json:"draft_id,omitempty"`
	PendingAction *PendingAction         `json:"pending_action,omitempty"`
	HighlightLine int                    `json:"-"`
	StagedPayment *StagedPayment         `json:"-"`
	UndoStack     []Document             `json:"-"`
	ChoiceContext map[string]interface{} `json:"-"`
	Messages      []ChatMessage          `json:"-"`
	FailCount     int                    `json:"-"`
	LastFailKind  string                 `json:"-"`
	LastSpeech    string                 `json:"-"`
	LastActivity  time.Time              `json:"last_activity"`
}

type VoiceTurnLog struct {
	TurnID         string    `json:"turn_id"`
	SessionID      string    `json:"-"`
	TranscriptRaw  string    `json:"transcript_raw"`
	TranscriptNorm string    `json:"transcript_norm"`
	Intent         string    `json:"intent"`
	Reply          string    `json:"reply"`
	Planner        string    `json:"planner"`
	LLMModel       string    `json:"llm_model"`
	SttMs          int64     `json:"stt_ms"`
	LlmMs          int64     `json:"llm_ms"`
	TtsMs          int64     `json:"tts_ms"`
	CreatedAt      time.Time `json:"created_at"`
}

type View struct {
	V    int         `json:"v"`
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type TurnResponse struct {
	TurnID        string                 `json:"turn_id"`
	Transcript    string                 `json:"transcript"`
	Normalized    string                 `json:"normalized"`
	Intent        string                 `json:"intent"`
	Slots         map[string]interface{} `json:"slots"`
	State         DialogueState          `json:"state"`
	PendingAction *PendingAction         `json:"pending_action"`
	View          View                   `json:"view"`
	DisplayText   string                 `json:"display_text"`
	SpeechText    string                 `json:"speech_text"`
	MicState      string                 `json:"mic_state"`
	Planner       string                 `json:"planner"`
	LLMModel      string                 `json:"llm_model"`
	DemoMode      bool                   `json:"demo_mode,omitempty"`
}

type EventRequest struct {
	TurnID          string `json:"turn_id"`
	Type            string `json:"type"` // confirm, deny, select, undo, action, text
	PendingActionID string `json:"pending_action_id,omitempty"`
	Value           string `json:"value,omitempty"`
	Action          string `json:"action,omitempty"`
	Text            string `json:"text,omitempty"`
}

type HomeSummary struct {
	TodaySalePaise        int64           `json:"today_sale_paise"`
	OutstandingTotalPaise int64           `json:"outstanding_total_paise"`
	InvoicesToday         int             `json:"invoices_today"`
	LowStockCount         int             `json:"low_stock_count"`
	RecentInvoices        []RecentInvoice `json:"recent_invoices"`
}

type RecentInvoice struct {
	ID         string `json:"id"`
	Number     string `json:"number"`
	PartyName  string `json:"party_name"`
	TotalPaise int64  `json:"total_paise"`
	Status     string `json:"status"`
}

type SalesSeriesPoint struct {
	Date       string `json:"date"`
	TotalPaise int64  `json:"total_paise"`
}

type TopItemRow struct {
	ItemID     string `json:"item_id"`
	Name       string `json:"name"`
	Quantity   string `json:"quantity"`
	Unit       string `json:"unit"`
	ValuePaise int64  `json:"value_paise"`
}

type SalesSummaryReport struct {
	Period       string             `json:"period"`
	TotalPaise   int64              `json:"total_paise"`
	BillCount    int                `json:"bill_count"`
	AvgBillPaise int64              `json:"avg_bill_paise"`
	TaxPaise     int64              `json:"tax_paise"`
	Series       []SalesSeriesPoint `json:"series"`
	TopItems     []TopItemRow       `json:"top_items"`
}

type OutstandingRow struct {
	PartyID           string `json:"party_id"`
	Name              string `json:"name"`
	Phone             string `json:"phone,omitempty"`
	DuePaise          int64  `json:"due_paise"`
	OldestInvoiceDate string `json:"oldest_invoice_date,omitempty"`
	OldestDays        int    `json:"oldest_days"`
}

type OutstandingReport struct {
	TotalPaise int64            `json:"total_paise"`
	Rows       []OutstandingRow `json:"rows"`
}

type LowStockRow struct {
	ItemID    string `json:"item_id"`
	Name      string `json:"name"`
	StockQty  string `json:"stock_qty"`
	Threshold string `json:"threshold"`
	Unit      string `json:"unit"`
}

type STTPromptContext struct {
	CustomerNames []string `json:"customer_names"`
	ItemNames     []string `json:"item_names"`
}
