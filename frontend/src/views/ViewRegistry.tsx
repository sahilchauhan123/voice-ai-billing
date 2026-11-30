import {
  AmountConfirmDataSchema,
  BalanceCardDataSchema,
  ChoiceListDataSchema,
  DestructiveConfirmDataSchema,
  DraftDataSchema,
  ErrorBannerDataSchema,
  HomeDataSchema,
  InvoiceSavedDataSchema,
  LowStockListDataSchema,
  MasterConfirmDataSchema,
  OutstandingListDataSchema,
  ReminderPreviewDataSchema,
  SalesSummaryDataSchema,
  UnsupportedDataSchema,
  ViewPayload,
} from '../models/viewSchemas';
import { ChoiceListView } from './ChoiceListView';
import { AmountConfirmView, DestructiveConfirmView, MasterConfirmView } from './ConfirmViews';
import { DraftInvoiceView } from './DraftInvoiceView';
import { ErrorBannerView, SalesSummaryView, UnsupportedView } from './FeedbackViews';
import { HomeView } from './HomeView';
import { InvoiceSavedView } from './InvoiceSavedView';
import { BalanceCardView, ReminderPreviewView } from './LedgerViews';
import { LowStockListView, OutstandingListView } from './ReportListViews';

interface Props {
  view: ViewPayload | null;
  loading: boolean;
  sendEvent: (payload: { type: string; text?: string; action?: string; pending_action_id?: string; value?: string }) => void;
  onRetryMic: () => void;
}

export function ViewRegistry({ view, loading, sendEvent, onRetryMic }: Props) {
  if (loading && !view) {
    return <div className="h-48 rounded-2xl bg-slate-200 animate-pulse" />;
  }
  if (!view || view.type === 'none') return null;

  switch (view.type) {
    case 'home': {
      return null;
    }
    case 'draft_invoice': {
      const parsed = DraftDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid draft view' }} onRetry={onRetryMic} />;
      return (
        <DraftInvoiceView
          data={parsed.data}
          onSave={() => sendEvent({ type: 'action', action: 'save' })}
          onConfirm={(id) => sendEvent({ type: 'confirm', pending_action_id: id })}
          onUndo={() => sendEvent({ type: 'undo' })}
          onDiscard={() => sendEvent({ type: 'action', action: 'discard' })}
        />
      );
    }
    case 'choice_list': {
      const parsed = ChoiceListDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid choice view' }} onRetry={onRetryMic} />;
      return <ChoiceListView data={parsed.data} onSelect={(id) => sendEvent({ type: 'select', value: id })} onNone={() => sendEvent({ type: 'deny' })} />;
    }
    case 'amount_confirm': {
      const parsed = AmountConfirmDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid confirm view' }} onRetry={onRetryMic} />;
      return <AmountConfirmView data={parsed.data} onConfirm={(id) => sendEvent({ type: 'confirm', pending_action_id: id })} onDeny={() => sendEvent({ type: 'deny' })} />;
    }
    case 'master_confirm': {
      const parsed = MasterConfirmDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid master view' }} onRetry={onRetryMic} />;
      return <MasterConfirmView data={parsed.data} onConfirm={(id) => sendEvent({ type: 'confirm', pending_action_id: id })} onDeny={() => sendEvent({ type: 'deny' })} />;
    }
    case 'destructive_confirm': {
      const parsed = DestructiveConfirmDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid destructive view' }} onRetry={onRetryMic} />;
      return <DestructiveConfirmView data={parsed.data} onConfirm={(id) => sendEvent({ type: 'confirm', pending_action_id: id })} onDeny={() => sendEvent({ type: 'deny' })} />;
    }
    case 'invoice_saved': {
      const parsed = InvoiceSavedDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid saved view' }} onRetry={onRetryMic} />;
      return <InvoiceSavedView data={parsed.data} onDone={() => sendEvent({ type: 'action', action: 'discard' })} />;
    }
    case 'balance_card': {
      const parsed = BalanceCardDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid balance view' }} onRetry={onRetryMic} />;
      return <BalanceCardView data={parsed.data} onSendReminder={(name) => sendEvent({ type: 'text', text: `${name} ko reminder bhejo` })} />;
    }
    case 'reminder_preview': {
      const parsed = ReminderPreviewDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid reminder view' }} onRetry={onRetryMic} />;
      return <ReminderPreviewView data={parsed.data} />;
    }
    case 'sales_summary': {
      const parsed = SalesSummaryDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid sales view' }} onRetry={onRetryMic} />;
      return <SalesSummaryView data={parsed.data} />;
    }
    case 'outstanding_list': {
      const parsed = OutstandingListDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid outstanding view' }} onRetry={onRetryMic} />;
      return <OutstandingListView data={parsed.data} onSelectParty={(name) => sendEvent({ type: 'text', text: `${name} ka kitna baaki hai` })} />;
    }
    case 'low_stock_list': {
      const parsed = LowStockListDataSchema.safeParse(view.data);
      if (!parsed.success) return <ErrorBannerView data={{ kind: 'validation', message: 'Invalid low stock view' }} onRetry={onRetryMic} />;
      return <LowStockListView data={parsed.data} />;
    }
    case 'error_banner': {
      const parsed = ErrorBannerDataSchema.safeParse(view.data);
      return <ErrorBannerView data={parsed.success ? parsed.data : { kind: 'unknown', message: 'Something went wrong.' }} onRetry={onRetryMic} />;
    }
    case 'unsupported': {
      const parsed = UnsupportedDataSchema.safeParse(view.data);
      if (!parsed.success) return null;
      return <UnsupportedView data={parsed.data} />;
    }
    default:
      return <ErrorBannerView data={{ kind: 'unknown_view', message: `Unsupported view: ${view.type}` }} onRetry={onRetryMic} />;
  }
}
