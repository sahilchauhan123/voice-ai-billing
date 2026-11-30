import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import {
  AmountConfirmDataSchema,
  DestructiveConfirmDataSchema,
  formatINR,
  MasterConfirmDataSchema,
} from '../models/viewSchemas';

export function AmountConfirmView({
  data,
  onConfirm,
  onDeny,
}: {
  data: z.infer<typeof AmountConfirmDataSchema>;
  onConfirm: (id?: string) => void;
  onDeny: () => void;
}) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a]">Confirm {data.kind}</h2>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="rounded-lg bg-[#eff6ff] border border-[#bfdbfe] p-3">
          <p className="text-xs text-[#64748b]">{data.label}</p>
          <p className="text-2xl font-bold text-[#0f172a] tabular-nums mt-0.5">{formatINR(data.value_paise)}</p>
          <p className="text-xs text-[#334155] mt-0.5">({data.readback_words})</p>
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onDeny}>
            Cancel
          </Button>
          <Button onClick={() => onConfirm(data.pending_action?.id)}>Confirm</Button>
        </div>
      </CardContent>
    </Card>
  );
}

export function MasterConfirmView({
  data,
  onConfirm,
  onDeny,
}: {
  data: z.infer<typeof MasterConfirmDataSchema>;
  onConfirm: (id?: string) => void;
  onDeny: () => void;
}) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a] capitalize">New {data.kind}</h2>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="rounded-lg bg-[#eff6ff] border border-[#bfdbfe] p-3 space-y-1">
          {Object.entries(data.fields).map(([k, v]) => (
            <p key={k} className="text-sm text-[#0f172a]">
              <span className="font-medium capitalize text-[#64748b]">{k}: </span>
              <span className="font-semibold">{v || '—'}</span>
            </p>
          ))}
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onDeny}>
            Cancel
          </Button>
          <Button onClick={() => onConfirm(data.pending_action?.id)}>Confirm & Add</Button>
        </div>
      </CardContent>
    </Card>
  );
}

export function DestructiveConfirmView({
  data,
  onConfirm,
  onDeny,
}: {
  data: z.infer<typeof DestructiveConfirmDataSchema>;
  onConfirm: (id?: string) => void;
  onDeny: () => void;
}) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#dc2626]">Confirm Action</h2>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="rounded-lg bg-[#fef2f2] border border-[#fecaca] p-3 space-y-1">
          <p className="text-sm font-semibold text-[#0f172a]">{data.target_summary}</p>
          <p className="text-xs text-[#b91c1c]">{data.consequence_line}</p>
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onDeny}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={() => onConfirm(data.pending_action?.id)}>
            Confirm
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
