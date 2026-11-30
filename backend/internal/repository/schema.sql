CREATE TABLE IF NOT EXISTS shops (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    gstin TEXT NOT NULL DEFAULT '',
    state_code TEXT NOT NULL DEFAULT '03',
    address TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    invoice_seq INT NOT NULL DEFAULT 1,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS parties (
    id UUID PRIMARY KEY,
    shop_id UUID NOT NULL REFERENCES shops(id),
    name TEXT NOT NULL,
    phone TEXT NOT NULL DEFAULT '',
    gstin TEXT NOT NULL DEFAULT '',
    state_code TEXT NOT NULL DEFAULT '',
    address TEXT NOT NULL DEFAULT '',
    balance_paise BIGINT NOT NULL DEFAULT 0,
    advance_paise BIGINT NOT NULL DEFAULT 0,
    last_invoice_date TEXT,
    last_reminded_at TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS items (
    id UUID PRIMARY KEY,
    shop_id UUID NOT NULL REFERENCES shops(id),
    name TEXT NOT NULL,
    unit TEXT NOT NULL,
    default_rate_paise BIGINT NOT NULL DEFAULT 0,
    gst_rate_bps INT NOT NULL DEFAULT 1800,
    hsn_sac TEXT NOT NULL DEFAULT '',
    stock_qty NUMERIC(12,3) NOT NULL DEFAULT 0.000,
    low_stock_threshold NUMERIC(12,3) NOT NULL DEFAULT 5.000,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS item_aliases (
    id UUID PRIMARY KEY,
    item_id UUID NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    alias TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS stock_movements (
    id UUID PRIMARY KEY,
    item_id UUID NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    delta NUMERIC(12,3) NOT NULL,
    reason TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    ref_doc_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS documents (
    id UUID PRIMARY KEY,
    shop_id UUID NOT NULL REFERENCES shops(id),
    session_id TEXT NOT NULL DEFAULT '',
    doc_type TEXT NOT NULL DEFAULT 'invoice',
    status TEXT NOT NULL DEFAULT 'draft',
    number TEXT NOT NULL DEFAULT '',
    party_id UUID REFERENCES parties(id),
    doc_date TEXT NOT NULL,
    due_date TEXT NOT NULL DEFAULT '',
    place_of_supply TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    cancel_reason TEXT NOT NULL DEFAULT '',
    discount_type TEXT NOT NULL DEFAULT 'none',
    discount_value BIGINT NOT NULL DEFAULT 0,
    subtotal_paise BIGINT NOT NULL DEFAULT 0,
    discount_paise BIGINT NOT NULL DEFAULT 0,
    taxable_paise BIGINT NOT NULL DEFAULT 0,
    cgst_paise BIGINT NOT NULL DEFAULT 0,
    sgst_paise BIGINT NOT NULL DEFAULT 0,
    igst_paise BIGINT NOT NULL DEFAULT 0,
    round_off_paise BIGINT NOT NULL DEFAULT 0,
    total_paise BIGINT NOT NULL DEFAULT 0,
    paid_paise BIGINT NOT NULL DEFAULT 0,
    balance_due_paise BIGINT NOT NULL DEFAULT 0,
    version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS document_lines (
    id UUID PRIMARY KEY,
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    position INT NOT NULL,
    item_id UUID REFERENCES items(id),
    item_name TEXT NOT NULL,
    quantity NUMERIC(12,3) NOT NULL,
    unit TEXT NOT NULL,
    rate_paise BIGINT NOT NULL,
    gst_rate_bps INT NOT NULL,
    taxable_paise BIGINT NOT NULL,
    cgst_paise BIGINT NOT NULL,
    sgst_paise BIGINT NOT NULL,
    igst_paise BIGINT NOT NULL,
    amount_paise BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY,
    shop_id UUID NOT NULL REFERENCES shops(id),
    party_id UUID NOT NULL REFERENCES parties(id),
    invoice_id UUID REFERENCES documents(id),
    amount_paise BIGINT NOT NULL,
    mode TEXT NOT NULL,
    payment_date TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    voided BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS payment_allocations (
    id UUID PRIMARY KEY,
    payment_id UUID NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    applied_paise BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS voice_sessions (
    id UUID PRIMARY KEY,
    shop_id UUID NOT NULL REFERENCES shops(id),
    state TEXT NOT NULL,
    prev_state TEXT NOT NULL DEFAULT 'IDLE',
    draft_id TEXT NOT NULL DEFAULT '',
    pending_action JSONB,
    staged_payment JSONB,
    undo_stack JSONB,
    choice_context JSONB,
    messages JSONB,
    fail_count INT NOT NULL DEFAULT 0,
    last_fail_kind TEXT NOT NULL DEFAULT '',
    last_speech TEXT NOT NULL DEFAULT '',
    last_activity TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS voice_turns (
    turn_id UUID PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES voice_sessions(id) ON DELETE CASCADE,
    transcript_raw TEXT NOT NULL DEFAULT '',
    transcript_norm TEXT NOT NULL DEFAULT '',
    intent TEXT NOT NULL DEFAULT '',
    reply TEXT NOT NULL DEFAULT '',
    planner TEXT NOT NULL DEFAULT 'deterministic',
    llm_model TEXT NOT NULL DEFAULT '',
    stt_ms BIGINT NOT NULL DEFAULT 0,
    llm_ms BIGINT NOT NULL DEFAULT 0,
    tts_ms BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key TEXT PRIMARY KEY,
    req_hash TEXT NOT NULL,
    status_code INT NOT NULL,
    response_body BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS confirmation_tokens (
    token UUID PRIMARY KEY,
    action TEXT NOT NULL,
    target_id TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used BOOLEAN NOT NULL DEFAULT FALSE
);

