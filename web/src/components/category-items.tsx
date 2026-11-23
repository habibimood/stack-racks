import { Fragment } from 'react'

import type { Schemas } from '@/api/client'
import { SelectGroup, SelectItem, SelectLabel, SelectSeparator } from '@/components/ui/select'
import { CategoryIcon } from '@/components/category-icon'
import { groupByKind, KIND_LABELS } from '@/lib/categories'

/**
 * The selectable categories as Select items, grouped by kind ("Expenses",
 * "Income", ...), each with its chart color. Item values are category ids.
 */
export function CategoryItems({ categories }: { categories: Schemas['Category'][] }) {
  return groupByKind(categories).map(([kind, list], i) => (
    <Fragment key={kind}>
      {i > 0 && <SelectSeparator />}
      <SelectGroup>
        <SelectLabel>{KIND_LABELS[kind]}</SelectLabel>
        {list.map((c) => (
          <SelectItem key={c.id} value={String(c.id)}>
            <CategoryIcon icon={c.icon} color={c.color} className="text-base" />
            {c.name}
          </SelectItem>
        ))}
      </SelectGroup>
    </Fragment>
  ))
}
