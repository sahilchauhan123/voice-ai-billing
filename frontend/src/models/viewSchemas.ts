import { z } from 'zod';

export const ViewSchema = z.object({
  v: z.literal(1),
  type: z.string(),
  data: z.unknown(),
});

export const HomeDataSchema = z.object({
  today_sale_paise: z.number(),
  outstanding_total_paise: z.number(),
  invoices_today: z.number(),
  low_stock_count: z.number(),
  recent_invoices: z
    .array(
      z.object({
        id: z.string(),
        number: z.string(),
        party_name: z.string(),
        total_paise: z.number(),
        status: z.string(),
      })
    )
    .nullable()
    .optional(),
});

export const DraftDataSchema = z.object({
  draft: z.object({
    id: z.string(),
    party: z
      .object({
        id: z.string(),
        name: z.string(),
        balance_paise: z.number(),
      })
      .nullable()
      .optional(),
    lines: z
      .array(
        z.object({
          id: z.string(),
          position: z.number(),
          item_name: z.string(),
          quantity: z.string(),
          unit: z.string(),
          rate_paise: z.number(),
          amount_paise: z.number(),
        })
      )
      .nullable()
      .optional(),
    totals: z.object({
      subtotal_paise: z.number(),
      cgst_paise: z.number(),
      sgst_paise: z.number(),
      igst_paise: z.number(),
      round_off_paise: z.number(),
      total_paise: z.number(),
      paid_paise: z.number(),
      balance_due_paise: z.number(),
    }),
  }),
  highlight_line: z.number().optional(),
  emphasize_save: z.boolean().optional(),
  pending_action: z
    .object({
      id: z.string(),
      kind: z.string(),
      summary: z.string(),
    })
    .nullable()
    .optional(),
});

export const InvoiceSavedDataSchema = z.object({
  invoice_id: z.string(),
  number: z.string(),
  total_paise: z.number(),
  due_paise: z.number(),
  whatsapp_url: z.string(),
});

export const SalesSummaryDataSchema = z.object({
  period: z.string(),
  total: z.number(),
  bill_count: z.number(),
});

export const ErrorBannerDataSchema = z.object({
  kind: z.string(),
  message: z.string(),
});

export const UnsupportedDataSchema = z.object({
  capabilities: z.array(z.string()),
});

export type ViewPayload = z.infer<typeof ViewSchema>;

export interface TurnResponse {
  turn_id: string;
  transcript: string;
  normalized: string;
  intent: string;
  state: string;
  view: ViewPayload;
  display_text: string;
  speech_text: string;
  mic_state: string;
  planner: string;
  demo_mode?: boolean;
}

export function formatINR(paise: number): string {
  const neg = paise < 0;
  const abs = Math.abs(paise);
  const rupees = Math.floor(abs / 100);
  const rem = abs % 100;
  const formatted = rupees.toLocaleString('en-IN');
  const prefix = neg ? '-₹' : '₹';
  return rem === 0 ? `${prefix}${formatted}` : `${prefix}${formatted}.${String(rem).padStart(2, '0')}`;
}


export const ChoiceListDataSchema = z.object({
  prompt: z.string(),
  options: z.array(
    z.object({
      id: z.string(),
      label: z.string(),
      sublabel: z.string().optional(),
    })
  ),
});

export const AmountConfirmDataSchema = z.object({
  kind: z.string(),
  label: z.string(),
  value_paise: z.number(),
  readback_words: z.string(),
  pending_action: z
    .object({
      id: z.string(),
      kind: z.string(),
      summary: z.string(),
    })
    .nullable()
    .optional(),
});

export const MasterConfirmDataSchema = z.object({
  kind: z.string(),
  fields: z.record(z.string()),
  pending_action: z
    .object({
      id: z.string(),
      kind: z.string(),
      summary: z.string(),
    })
    .nullable()
    .optional(),
});

export const DestructiveConfirmDataSchema = z.object({
  target_summary: z.string(),
  consequence_line: z.string(),
  pending_action: z
    .object({
      id: z.string(),
      kind: z.string(),
      summary: z.string(),
    })
    .nullable()
    .optional(),
});

export const BalanceCardDataSchema = z.object({
  customer: z.object({
    id: z.string(),
    name: z.string(),
    phone: z.string().optional(),
  }),
  balance_paise: z.number(),
  entries: z
    .array(
      z.object({
        date: z.string(),
        type: z.string(),
        ref: z.string(),
        debit_paise: z.number(),
        credit_paise: z.number(),
        balance_paise: z.number(),
      })
    )
    .nullable()
    .optional(),
});

export const ReminderPreviewDataSchema = z.object({
  message_text: z.string(),
  phone: z.string(),
  whatsapp_url: z.string(),
});

export const OutstandingListDataSchema = z.object({
  total_paise: z.number(),
  rows: z.array(
    z.object({
      party_id: z.string(),
      name: z.string(),
      phone: z.string().optional(),
      due_paise: z.number(),
      oldest_days: z.number().optional(),
    })
  ),
});

export const LowStockListDataSchema = z.object({
  rows: z.array(
    z.object({
      item_id: z.string(),
      name: z.string(),
      stock_qty: z.string(),
      threshold: z.string(),
      unit: z.string(),
    })
  ),
});
