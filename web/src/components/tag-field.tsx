import { X } from 'lucide-react'
import { useId } from 'react'

import { useTags } from '@/api/queries'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { TAG_NAME_MAX } from '@/lib/tags'

/**
 * Pick a tag or type a new one. Suggests existing tags as you type; a name no
 * tag has creates the tag when saved. Blank means no tag.
 */
export function TagField({
  id,
  value,
  onChange,
  disabled,
}: {
  id?: string
  value: string
  onChange: (value: string) => void
  disabled?: boolean
}) {
  const listId = useId()
  const tags = useTags()
  return (
    <div className="relative">
      <Input
        id={id}
        value={value}
        list={listId}
        maxLength={TAG_NAME_MAX}
        autoComplete="off"
        placeholder="No tag. Type to add one, e.g. New York Trip"
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
        className={value ? 'pr-9' : undefined}
      />
      <datalist id={listId}>
        {tags.data?.map((t) => (
          <option key={t.id} value={t.name} />
        ))}
      </datalist>
      {value && !disabled && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="text-muted-foreground absolute top-1/2 right-1 size-7 -translate-y-1/2"
          aria-label="Clear tag"
          onClick={() => onChange('')}
        >
          <X className="size-3.5" />
        </Button>
      )}
    </div>
  )
}
