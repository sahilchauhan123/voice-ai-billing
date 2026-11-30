import { MessageCircle } from 'lucide-react';
import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../components/ui/table';
import { BalanceCardDataSchema, formatINR, ReminderPreviewDataSchema } from '../models/viewSchemas';

export function BalanceCardView({
  data,
  onSendReminder,
}: {
  data: z.infer<typeof BalanceCardDataSchema>;
  onSendReminder: (name: string) => void;
}) {
  const entries = data.entries ?? [];
  return (
    <Card>
      <CardHeader>
        <div>
          <h2 className="text-base font-semibold text-[#0f172a]">{data.customer.name}</h2>
          {data.customer.phone && <p className="text-xs text-[#64748b] tabular-nums">{data.customer.phone}</p>}
        </div>
        <span className="rounded-md bg-[#fef3c7] text-[#b45309] px-2.5 py-1 text-xs font-semibold tabular-nums">
          Due {formatINR(data.balance_paise)}
        </span>
      </CardHeader>

      <CardContent className="space-y-3 p-0">
        {entries.length > 0 && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Date</TableHead>
                <TableHead>Type</TableHead>
                <TableHead>Ref</TableHead>
                <TableHead className="text-right">Amount</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {entries.map((e, i) => (
                <TableRow key={i}>
                  <TableCell className="tabular-nums text-[#64748b]">{e.date}</TableCell>
                  <TableCell className="capitalize">{e.type}</TableCell>
                  <TableCell className="tabular-nums">{e.ref}</TableCell>
                  <TableCell className="text-right font-semibold tabular-nums">
                    {e.debit_paise > 0 ? `+${formatINR(e.debit_paise)}` : `-${formatINR(e.credit_paise)}`}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        <div className="px-4 pb-4 pt-1 flex justify-end">
          <Button variant="whatsapp" size="sm" onClick={() => onSendReminder(data.customer.name)}>
            <MessageCircle className="w-3.5 h-3.5" /> Send Reminder
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

export function ReminderPreviewView({ data }: { data: z.infer<typeof ReminderPreviewDataSchema> }) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a]">WhatsApp Reminder</h2>
        <span className="rounded-md bg-[#f1f5f9] text-[#334155] px-2 py-0.5 text-xs tabular-nums">{data.phone}</span>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="rounded-lg bg-[#f8fafc] border border-[#e2e8f0] p-3 text-sm text-[#334155]">
          {data.message_text}
        </div>
        <a
          href={data.whatsapp_url}
          target="_blank"
          rel="noreferrer"
          className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-md bg-[#25d366] hover:bg-[#1ebe5d] px-4 text-sm font-medium text-white transition-colors"
        >
          <MessageCircle className="w-4 h-4" /> Open WhatsApp
        </a>
      </CardContent>
    </Card>
  );
}
