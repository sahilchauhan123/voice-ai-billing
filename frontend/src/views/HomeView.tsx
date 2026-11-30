import { Plus } from 'lucide-react';
import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../components/ui/table';
import { formatINR, HomeDataSchema } from '../models/viewSchemas';

type HomeData = z.infer<typeof HomeDataSchema>;

const SUPPORTED_FEATURES = [
  'Create GST invoices by voice or text in any language',
  'Add, edit, or remove line items, quantities, rates, and discounts',
  'Record cash/UPI payments and track customer balances',
  'Check sales summaries, pending dues, and low-stock alerts',
  'Generate invoice PDFs and share on WhatsApp',
];

export function HomeView({
  data,
  onQuickBill,
  onQuery,
}: {
  data: HomeData;
  onQuickBill: () => void;
  onQuery: (text: string) => void;
}) {
  const recent = data.recent_invoices ?? [];

  return (
    <div className="space-y-3">
      <Card>
        <CardContent className="p-0">
          {recent.length === 0 ? (
            <div className="p-4 space-y-2">
              <p className="text-xs font-semibold uppercase tracking-wide text-[#64748b]">Supported Features</p>
              <ul className="list-disc pl-5 space-y-1 text-[13px] text-[#334155]">
                {SUPPORTED_FEATURES.map((feat) => (
                  <li key={feat}>{feat}</li>
                ))}
              </ul>
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Amount</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Bill #</TableHead>
                  <TableHead>Customer</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {recent.map((inv) => (
                  <TableRow key={inv.id}>
                    <TableCell className="font-semibold text-[#0f172a] tabular-nums">{formatINR(inv.total_paise)}</TableCell>
                    <TableCell>
                      <span className="inline-flex items-center rounded-md bg-[#dcfce7] text-[#15803d] px-2 py-0.5 text-xs font-medium">
                        {inv.status}
                      </span>
                    </TableCell>
                    <TableCell className="tabular-nums text-[#334155]">{inv.number}</TableCell>
                    <TableCell className="font-medium text-[#0f172a]">{inv.party_name}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
