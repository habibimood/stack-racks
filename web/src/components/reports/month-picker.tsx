import { ChevronLeft, ChevronRight } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { currentMonth, formatMonth, shiftMonth } from '@/lib/month'

/** Steps between months. By default it can go back freely but not past the current month. */
export function MonthPicker({
  month,
  onChange,
  min,
  max = currentMonth(),
}: {
  month: string
  onChange: (month: string) => void
  min?: string
  max?: string
}) {
  return (
    <div className="flex items-center gap-1">
      <Button
        variant="ghost"
        size="icon"
        aria-label="Previous month"
        disabled={min !== undefined && month <= min}
        onClick={() => onChange(shiftMonth(month, -1))}
      >
        <ChevronLeft />
      </Button>
      <span className="min-w-36 text-center text-sm font-medium tabular-nums" aria-live="polite">
        {formatMonth(month)}
      </span>
      <Button
        variant="ghost"
        size="icon"
        aria-label="Next month"
        disabled={month >= max}
        onClick={() => onChange(shiftMonth(month, 1))}
      >
        <ChevronRight />
      </Button>
    </div>
  )
}
