import { AlertCircle } from 'lucide-react';
import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import {
  ErrorBannerDataSchema,
  formatINR,
  SalesSummaryDataSchema,
  UnsupportedDataSchema,
} from '../models/viewSchemas';

export function SalesSummaryView({ data }: { data: z.infer<typeof SalesSummaryDataSchema> }) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a]">Sales Summary</h2>
        <span className="rounded-md bg-[#eff6ff] text-[#2563eb] px-2.5 py-0.5 text-xs font-medium uppercase">
          {data.period}
        </span>
      </CardHeader>
      <CardContent className="space-y-2">
        <p className="text-2xl font-bold text-[#0f172a] tabular-nums">{formatINR(data.total)}</p>
        <p className="text-xs text-[#64748b] tabular-nums">{data.bill_count} bills</p>
      </CardContent>
    </Card>
  );
}

export function ErrorBannerView({ data, onRetry }: { data: z.infer<typeof ErrorBannerDataSchema>; onRetry: () => void }) {
  return (
    <Card className="border-[#fecaca] bg-[#fef2f2]">
      <CardContent className="flex items-center justify-between gap-3 py-3">
        <div className="flex items-center gap-2 text-sm font-medium text-[#b91c1c]">
          <AlertCircle className="w-4 h-4 shrink-0" />
          <span>{data.message}</span>
        </div>
        <Button variant="outline" size="sm" onClick={onRetry}>
          Retry
        </Button>
      </CardContent>
    </Card>
  );
}

export function UnsupportedView({ data }: { data: z.infer<typeof UnsupportedDataSchema> }) {
  return (
    <Card>
      <CardHeader className="bg-[#fef3c7]/40">
        <h2 className="text-sm font-semibold text-[#b45309]">Not supported yet. You can try:</h2>
      </CardHeader>
      <CardContent>
        <ul className="list-disc pl-5 space-y-1 text-[13px] text-[#334155]">
          {data.capabilities.map((cap, idx) => (
            <li key={idx}>{cap}</li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
