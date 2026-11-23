import { Search } from 'lucide-react'
import { useState } from 'react'

import { CategoryIcon } from '@/components/category-icon'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { iconLabel, iconOf, searchIcons } from '@/lib/category-icons'
import { cn } from '@/lib/utils'

/** A category's icon as a button; opens a searchable grid of icons. */
export function IconPicker({
  icon,
  color,
  label,
  disabled,
  onChange,
}: {
  icon: string
  color: string
  /** Accessible name, e.g. "Icon for Food & Drink". */
  label: string
  disabled?: boolean
  onChange: (icon: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const current = iconOf(icon)
  const groups = searchIcons(query)
  const pick = (i: string) => {
    setOpen(false)
    setQuery('')
    if (i !== icon) onChange(i)
  }
  return (
    <Popover
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (!o) setQuery('')
      }}
    >
      <PopoverTrigger
        aria-label={label}
        disabled={disabled}
        className="ring-offset-background focus-visible:ring-ring hover:bg-muted flex size-7 shrink-0 items-center justify-center rounded-lg border transition focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:opacity-50"
      >
        <CategoryIcon icon={current} color={color} className="text-lg" />
      </PopoverTrigger>
      <PopoverContent className="w-80 p-0" align="start">
        <div className="relative border-b p-2">
          <Search className="text-muted-foreground pointer-events-none absolute top-1/2 left-4 size-4 -translate-y-1/2" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search icons"
            aria-label="Search icons"
            className="pl-8"
          />
        </div>
        <div className="max-h-72 space-y-3 overflow-y-auto p-2">
          {groups.length === 0 ? (
            <p className="text-muted-foreground py-6 text-center text-sm">No icons match.</p>
          ) : (
            groups.map((g) => (
              <div key={g.title} role="listbox" aria-label={g.title}>
                <p className="text-muted-foreground mb-1 px-1 text-xs">{g.title}</p>
                <div className="grid grid-cols-8 gap-1">
                  {g.icons.map((i) => (
                    <button
                      key={i}
                      type="button"
                      role="option"
                      aria-selected={i === current}
                      aria-label={iconLabel(i)}
                      title={iconLabel(i)}
                      onClick={() => pick(i)}
                      className={cn(
                        'hover:bg-muted flex size-8 items-center justify-center rounded-md transition',
                        i === current && 'bg-muted ring-foreground ring-2',
                      )}
                    >
                      <CategoryIcon icon={i} color={i === current ? color : undefined} className="text-xl" />
                    </button>
                  ))}
                </div>
              </div>
            ))
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}
