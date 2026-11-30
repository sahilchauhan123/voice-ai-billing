import { z } from 'zod';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../components/ui/table';
import { formatINR, LowStockListDataSchema, OutstandingListDataSchema } from '../models/viewSchemas';

export function OutstandingListView({
  data,
  onSelectParty,
}: {
  data: z.infer<typeof OutstandingListDataSchema>;
  onSelectParty: (name: string) => void;
}) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a]">Pending Receivables</h2>
        <span className="rounded-md bg-[#fef2f2] text-[#b91c1c] px-2.5 py-1 text-xs font-semibold tabular-nums">
          Total {formatINR(data.total_paise)}
        </span>
      </CardHeader>
      <CardContent className="p-0">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Customer</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right">Due</TableHead>
              <TableHead className="text-right">Action</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data.rows.map((r) => (
              <TableRow key={r.party_id} className="cursor-pointer" onClick={() => onSelectParty(r.name)}>
                <TableCell className="font-medium text-[#0f172a]">{r.name}</TableCell>
                <TableCell>
                  <span className="inline-block rounded-md bg-[#fef3c7] text-[#b45309] px-2 py-0.5 text-xs font-medium">
                    pending
                  </span>
                  {r.oldest_days ? (
                    <p className="text-[11px] text-[#dc2626] mt-0.5 tabular-nums">since {r.oldest_days} days</p>
                  ) : null}
                </TableCell>
                <TableCell className="text-right font-semibold text-[#0f172a] tabular-nums">
                  {formatINR(r.due_paise)}
                </TableCell>
                <TableCell className="text-right">
                  <span className="inline-flex h-7 items-center rounded-md bg-[#f3e8ff] text-[#6b21a8] px-2.5 text-xs font-medium">
                    View
                  </span>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  );
}

export function LowStockListView({ data }: { data: z.infer<typeof LowStockListDataSchema> }) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a]">Low Stock Items</h2>
        <span className="rounded-md bg-[#f1f5f9] text-[#334155] px-2 py-0.5 text-xs font-medium tabular-nums">
          {data.rows.length} items
        </span>
      </CardHeader>
      <CardContent className="p-0">
        {data.rows.length === 0 ? (
          <p className="p-4 text-[13px] text-[#64748b]">All items are sufficiently stocked.</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Item</TableHead>
                <TableHead className="text-right">Stock</TableHead>
                <TableHead className="text-right">Threshold</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.rows.map((r) => (
                <TableRow key={r.item_id}>
                  <TableCell className="font-medium text-[#0f172a]">{r.name}</TableCell>
                  <TableCell className="text-right font-semibold text-[#dc2626] tabular-nums">
                    {parseFloat(r.stock_qty)} {r.unit}
                  </TableCell>
                  <TableCell className="text-right text-[#64748b] tabular-nums">
                    {parseFloat(r.threshold)} {r.unit}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
