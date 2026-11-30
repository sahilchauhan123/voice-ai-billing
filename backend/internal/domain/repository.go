package domain

import (
	"context"
	"errors"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrDraftExpired     = errors.New("draft expired")
	ErrValidationFailed = errors.New("validation failed")
	ErrInvalidConfirm   = errors.New("confirmation invalid")
)

type DocumentFilter struct {
	Status   string
	PartyID  string
	DateFrom string
	DateTo   string
	Search   string
	SortDesc bool
	Page     int
	PerPage  int
}

type PartyFilter struct {
	Search     string
	HasBalance bool
	Page       int
	PerPage    int
}

type ItemFilter struct {
	Search   string
	LowStock bool
	Page     int
	PerPage  int
}

type PaymentFilter struct {
	PartyID   string
	InvoiceID string
	DateFrom  string
	DateTo    string
	Page      int
	PerPage   int
}

// Repository defines all persistence operations (SOLID Dependency Inversion).
type Repository interface {
	BackendKind() string

	// Shop & Settings
	GetShop(ctx context.Context) (Shop, error)
	GetSettings(ctx context.Context) (Settings, error)
	UpdateSettings(ctx context.Context, patch map[string]interface{}) (Settings, error)
	GetHomeSummary(ctx context.Context) (HomeSummary, error)
	GetSTTPromptContext(ctx context.Context) (STTPromptContext, error)

	// Parties
	CreateParty(ctx context.Context, p Party) (Party, error)
	ListParties(ctx context.Context, f PartyFilter) ([]Party, int, error)
	GetParty(ctx context.Context, id string) (Party, error)
	UpdateParty(ctx context.Context, id string, patch map[string]interface{}) (Party, error)
	GetPartyLedger(ctx context.Context, id string, dateFrom, dateTo string, page, perPage int) ([]LedgerEntry, int, error)
	MatchParty(ctx context.Context, query string, limit int) ([]PartyMatch, error)
	MarkPartyReminded(ctx context.Context, id string) error

	// Items
	CreateItem(ctx context.Context, it Item, aliases []string) (Item, error)
	ListItems(ctx context.Context, f ItemFilter) ([]Item, int, error)
	GetItem(ctx context.Context, id string) (Item, error)
	UpdateItem(ctx context.Context, id string, patch map[string]interface{}) (Item, error)
	MatchItem(ctx context.Context, query string, limit int) ([]ItemMatch, error)
	AddItemAlias(ctx context.Context, itemID, alias string) (ItemAlias, error)
	DeleteItemAlias(ctx context.Context, itemID, aliasID string) error
	AdjustStock(ctx context.Context, itemID, delta, reason, notes string) (string, error)
	GetLastCustomerRate(ctx context.Context, partyID, itemID string) (int64, bool, error)

	// Documents
	CreateDocument(ctx context.Context, doc Document) (Document, error)
	ListDocuments(ctx context.Context, f DocumentFilter) ([]Document, int, error)
	GetDocument(ctx context.Context, id string) (Document, error)
	UpdateDocument(ctx context.Context, doc Document) (Document, error)
	DeleteDocument(ctx context.Context, id string) error
	SaveInvoice(ctx context.Context, id string, payment *StagedPayment) (SaveInvoiceResult, error)
	CancelInvoice(ctx context.Context, id, reason string) (Document, error)
	ReopenInvoice(ctx context.Context, id string) (Document, error)

	// Payments
	RecordPayment(ctx context.Context, p Payment) (RecordPaymentResult, error)
	ListPayments(ctx context.Context, f PaymentFilter) ([]Payment, int, error)
	VoidPayment(ctx context.Context, id string) error

	// Reports
	GetSalesSummary(ctx context.Context, period, dateFrom, dateTo string) (SalesSummaryReport, error)
	GetOutstandingReceivables(ctx context.Context, limit int) (OutstandingReport, error)
	GetTopItems(ctx context.Context, period, sortBy string, limit int) ([]TopItemRow, error)
	GetLowStock(ctx context.Context) ([]LowStockRow, error)

	// Voice Sessions & Logs
	CreateSession(ctx context.Context) (*VoiceSession, error)
	GetSession(ctx context.Context, id string) (*VoiceSession, error)
	SaveSession(ctx context.Context, sess *VoiceSession) error
	DeleteSession(ctx context.Context, id string) error
	LogTurn(ctx context.Context, log VoiceTurnLog) error
	ListTurns(ctx context.Context, sessionID string, limit int) ([]VoiceTurnLog, error)

	// Security & Idempotency
	MintConfirmationToken(ctx context.Context, action, targetID, payloadHash string) (string, error)
	ValidateConfirmationToken(ctx context.Context, tok, action, targetID, payloadHash string) error
	GetIdempotent(ctx context.Context, key string) (status int, body []byte, reqHash string, ok bool, err error)
	SetIdempotent(ctx context.Context, key string, status int, body []byte, reqHash string) error
}

