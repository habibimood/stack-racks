import { iconOf } from '@/lib/category-icons'
import { cn } from '@/lib/utils'

/**
 * A category's Material Symbols icon. Decorative (aria-hidden): the category's
 * name is always shown or announced next to it. Size it with text-* classes.
 */
export function CategoryIcon({
  icon,
  color,
  filled,
  className,
}: {
  icon: string | null | undefined
  color?: string
  filled?: boolean
  className?: string
}) {
  return (
    <span
      aria-hidden
      translate="no"
      className={cn('material-symbols-rounded shrink-0', filled && 'filled', className)}
      style={color ? { color } : undefined}
    >
      {iconOf(icon)}
    </span>
  )
}
