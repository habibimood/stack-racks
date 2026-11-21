import type * as React from 'react'

import { cn } from '@/lib/utils'

/** Shared look for native form fields (select, textarea), matching Input. */
export const fieldClass =
  'border-input dark:bg-input/30 focus-visible:border-ring focus-visible:ring-ring/50 w-full rounded-md border bg-transparent px-3 py-1.5 text-sm shadow-xs outline-none focus-visible:ring-[3px] disabled:opacity-50'

/** A native <select> styled like the other inputs. */
export function NativeSelect({ className, ...props }: React.ComponentProps<'select'>) {
  return <select className={cn(fieldClass, 'h-9 pr-8', className)} {...props} />
}
