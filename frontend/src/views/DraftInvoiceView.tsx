import { ArrowRight, Package } from 'lucide-react';
import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../components/ui/table';
import { DraftDataSchema, formatINR } from '../models/viewSchemas';

type DraftData = z.infer<typeof DraftDataSchema>;

interface Props {
  data: DraftData;
  onSave: () => void;
  onConfirm: (pendingId: string) => void;
  onUndo: () => void;
  onDiscard: () => void;
}

export function DraftInvoiceView({ data, onSave, onConfirm, onUndo, onDiscard }: Props) {
  const { draft, highlight_line, emphasize_save, pending_action } = data;
  const lines = draft.lines ?? [];

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <h2 className="text-base font-semibold text-[#0f172a]">Create Invoice</h2>
          <span className="rounded bg-[#f1f5f9] px-2 py-0.5 text-[11px] font-medium text-[#334155]">DRAFT</span>
        </div>
        <Button size="sm" onClick={onSave} disabled={lines.length === 0}>
          Save <ArrowRight className="w-3.5 h-3.5" />
        </Button>
      </CardHeader>

      <CardContent className="space-y-3">
        <div className="rounded-lg bg-[#eff6ff] border border-[#bfdbfe] p-3 flex items-center justify-between">
          <div>
            <p className="text-xs font-semibold text-[#334155]">Select Customer</p>
            <p className="text-sm font-semibold text-[#0f172a] mt-0.5">{draft.party?.name ?? 'Walk-in Customer'}</p>
          </div>
          {draft.party && draft.party.balance_paise > 0 && (
            <span className="rounded-md bg-[#fef3c7] text-[#b45309] px-2.5 py-1 text-xs font-medium tabular-nums">
              Due {formatINR(draft.party.balance_paise)}
            </span>
          )}
        </div>

        <div className="rounded-lg bg-[#eff6ff] border border-[#bfdbfe] p-3 space-y-2.5">
          <div className="flex items-center justify-between">
            <p className="text-xs font-semibold text-[#334155]">Products & Services</p>
            <p className="text-xs text-[#64748b] tabular-nums">Items: {lines.length}</p>
          </div>

          <div className="rounded-md bg-white border border-[#e2e8f0] overflow-hidden">
            {lines.length === 0 ? (
              <div className="py-8 px-4 text-center space-y-1.5">
                <Package className="w-6 h-6 text-[#94a3b8] mx-auto" />
                <p className="text-[13px] text-[#64748b]">Speak or type an item to add it to this bill.</p>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>#</TableHead>
                    <TableHead>Product Name</TableHead>
                    <TableHead className="text-right">Qty</TableHead>
                    <TableHead className="text-right">Unit Price</TableHead>
                    <TableHead className="text-right">Total</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {lines.map((line) => (
                    <TableRow
                      key={line.id}
                      className={highlight_line === line.position ? 'bg-[#eff6ff]' : ''}
                    >
                      <TableCell className="text-[#64748b] tabular-nums">{line.position}</TableCell>
                      <TableCell className="font-medium text-[#0f172a]">{line.item_name}</TableCell>
                      <TableCell className="text-right tabular-nums">
                        {parseFloat(line.quantity)} {line.unit}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatINR(line.rate_paise)}</TableCell>
                      <TableCell className="text-right font-semibold text-[#0f172a] tabular-nums">
                        {formatINR(line.amount_paise)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 pt-1">
          <span className="rounded-md bg-[#f1f5f9] px-2.5 py-1 text-xs font-medium text-[#334155] tabular-nums">
            Subtotal {formatINR(draft.totals.subtotal_paise)}
          </span>
          <span className="rounded-md bg-[#f1f5f9] px-2.5 py-1 text-xs font-medium text-[#334155] tabular-nums">
            GST {formatINR(draft.totals.cgst_paise + draft.totals.sgst_paise + draft.totals.igst_paise)}
          </span>
          <span className="rounded-md bg-[#eff6ff] border border-[#bfdbfe] px-2.5 py-1 text-xs font-semibold text-[#0f172a] tabular-nums">
            Total {formatINR(draft.totals.total_paise)}
          </span>
          {draft.totals.paid_paise > 0 && (
            <span className="rounded-md bg-[#dcfce7] px-2.5 py-1 text-xs font-semibold text-[#15803d] tabular-nums">
              Paid {formatINR(draft.totals.paid_paise)}
            </span>
          )}
        </div>

        {pending_action ? (
          <div className="rounded-lg bg-[#eff6ff] border border-[#2563eb] p-3 flex items-center justify-between gap-3">
            <p className="text-sm font-semibold text-[#0f172a]">{pending_action.summary}</p>
            <div className="flex items-center gap-2 shrink-0">
              <Button variant="outline" size="sm" onClick={onDiscard}>
                Cancel
              </Button>
              <Button size="sm" onClick={() => onConfirm(pending_action.id)}>
                Confirm & Save
              </Button>
            </div>
          </div>
        ) : (
          <div className="flex items-center justify-end gap-2 pt-1 border-t border-[#f1f5f9]">
            <Button variant="outline" size="sm" onClick={onDiscard}>
              Discard
            </Button>
            <Button variant="secondary" size="sm" onClick={onUndo}>
              Undo
            </Button>
            <Button
              size="sm"
              onClick={onSave}
              disabled={lines.length === 0}
              className={emphasize_save ? 'ring-2 ring-[#2563eb]/40' : ''}
            >
              Save <ArrowRight className="w-3.5 h-3.5" />
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
