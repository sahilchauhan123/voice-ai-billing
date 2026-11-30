import { CheckCircle2, Download, MessageCircle } from 'lucide-react';
import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { formatINR, InvoiceSavedDataSchema } from '../models/viewSchemas';

type SavedData = z.infer<typeof InvoiceSavedDataSchema>;

export function InvoiceSavedView({ data, onDone }: { data: SavedData; onDone: () => void }) {
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CheckCircle2 className="w-5 h-5 text-[#15803d]" />
          <h2 className="text-base font-semibold text-[#0f172a]">Invoice Saved</h2>
        </div>
        <span className="rounded-md bg-[#dcfce7] text-[#15803d] px-2.5 py-0.5 text-xs font-medium">
          Saved
        </span>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="rounded-lg bg-[#eff6ff] border border-[#bfdbfe] p-3 flex items-center justify-between">
          <div>
            <p className="text-xs text-[#64748b]">Bill #</p>
            <p className="text-base font-semibold text-[#0f172a] tabular-nums">{data.number}</p>
          </div>
          <div className="text-right">
            <p className="text-xs text-[#64748b]">Total</p>
            <p className="text-lg font-bold text-[#0f172a] tabular-nums">{formatINR(data.total_paise)}</p>
          </div>
        </div>

        {data.due_paise > 0 && (
          <span className="inline-block rounded-md bg-[#fef3c7] text-[#b45309] px-2.5 py-1 text-xs font-medium tabular-nums">
            Pending {formatINR(data.due_paise)}
          </span>
        )}

        <iframe
          title={`Invoice ${data.number}`}
          src={`/api/v1/documents/${data.invoice_id}/pdf`}
          className="w-full h-80 rounded-lg border border-[#e2e8f0] bg-[#f8fafc]"
        />

        <div className="flex flex-wrap items-center gap-2 pt-1">
          <a
            href={`/api/v1/documents/${data.invoice_id}/pdf`}
            target="_blank"
            rel="noreferrer"
            download={`invoice-${data.number}.pdf`}
            className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-md bg-[#2563eb] hover:bg-[#1d4ed8] px-4 text-sm font-medium text-white transition-colors"
          >
            <Download className="w-4 h-4" /> Download PDF
          </a>
          {data.whatsapp_url && (
            <a
              href={data.whatsapp_url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-md bg-[#25d366] hover:bg-[#1ebe5d] px-4 text-sm font-medium text-white transition-colors"
            >
              <MessageCircle className="w-4 h-4" /> WhatsApp
            </a>
          )}
          <Button variant="outline" onClick={onDone} className="flex-1">
            Home
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
