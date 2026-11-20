import { Check } from 'lucide-react'
import { useState } from 'react'

import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'

// Presets: the built-in category colors and the custom palette (backend
// migration 00009), so picks stay in the same family. The color wheel covers
// anything else.
export const PRESET_COLORS = [
  '#ef4444', '#f97316', '#f59e0b', '#eab308', '#84cc16', '#22c55e', '#10b981', '#14b8a6',
  '#06b6d4', '#0ea5e9', '#3b82f6', '#6366f1', '#8b5cf6', '#a855f7', '#d946ef', '#ec4899',
  '#f43f5e', '#be185d', '#c2410c', '#b45309', '#a16207', '#15803d', '#0f766e', '#0369a1',
  '#4338ca', '#7e22ce', '#78716c', '#64748b', '#71717a', '#9ca3af',
]

export function ColorPicker({
  color,
  label,
  disabled,
  onChange,
}: {
  color: string
  /** Accessible name, e.g. "Color for Food & Drink". */
  label: string
  disabled?: boolean
  onChange: (color: string) => void
}) {
  const [open, setOpen] = useState(false)
  const pick = (c: string) => {
    setOpen(false)
    if (c.toLowerCase() !== color) onChange(c.toLowerCase())
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        aria-label={label}
        disabled={disabled}
        className="ring-offset-background focus-visible:ring-ring size-7 shrink-0 rounded-lg border border-black/10 transition hover:scale-110 focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:opacity-50 dark:border-white/15"
        style={{ background: color }}
      />
      <PopoverContent className="w-64" align="start">
        <div className="grid grid-cols-8 gap-1.5" role="listbox" aria-label="Preset colors">
          {PRESET_COLORS.map((c) => (
            <button
              key={c}
              type="button"
              role="option"
              aria-selected={c === color}
              aria-label={c}
              onClick={() => pick(c)}
              className={cn(
                'flex size-6 items-center justify-center rounded-md transition hover:scale-110',
                c === color && 'ring-foreground ring-2 ring-offset-1',
              )}
              style={{ background: c }}
            >
              {c === color && <Check className="size-3.5 text-white" />}
            </button>
          ))}
        </div>
        <label className="text-muted-foreground mt-3 flex items-center justify-between gap-2 text-xs">
          Any color
          <input
            type="color"
            value={color}
            aria-label="Any color"
            onChange={(e) => pick(e.target.value)}
            className="h-7 w-12 cursor-pointer rounded border-0 bg-transparent p-0"
          />
        </label>
      </PopoverContent>
    </Popover>
  )
}
