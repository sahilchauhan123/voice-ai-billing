import { z } from 'zod';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader } from '../components/ui/card';
import { ChoiceListDataSchema } from '../models/viewSchemas';

type ChoiceData = z.infer<typeof ChoiceListDataSchema>;

export function ChoiceListView({
  data,
  onSelect,
  onNone,
}: {
  data: ChoiceData;
  onSelect: (id: string) => void;
  onNone: () => void;
}) {
  return (
    <Card>
      <CardHeader>
        <h2 className="text-base font-semibold text-[#0f172a]">{data.prompt}</h2>
      </CardHeader>
      <CardContent className="space-y-2">
        {data.options.map((opt, idx) => (
          <button
            key={opt.id}
            onClick={() => onSelect(opt.id)}
            className="w-full flex items-center justify-between rounded-lg border border-[#e2e8f0] bg-white hover:bg-[#eff6ff] hover:border-[#2563eb] px-3 py-2.5 text-left transition-colors"
          >
            <div>
              <p className="text-sm font-semibold text-[#0f172a]">
                {idx + 1}. {opt.label}
              </p>
              {opt.sublabel && <p className="text-xs text-[#64748b] tabular-nums">{opt.sublabel}</p>}
            </div>
            <span className="rounded-md bg-[#eff6ff] text-[#2563eb] px-2.5 py-1 text-xs font-medium">Select</span>
          </button>
        ))}
        <div className="pt-1">
          <Button variant="outline" size="sm" onClick={onNone} className="w-full">
            None of these
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
