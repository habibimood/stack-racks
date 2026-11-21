const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['day', 86_400_000],
  ['hour', 3_600_000],
  ['minute', 60_000],
]

/** "just now", "5 minutes ago", "yesterday", "3 days ago". */
export function formatAgo(iso: string, now = Date.now()): string {
  const ms = now - new Date(iso).getTime()
  if (ms < 60_000) return 'just now'
  const fmt = new Intl.RelativeTimeFormat('en-US', { numeric: 'auto' })
  for (const [unit, size] of UNITS) {
    if (ms >= size) return fmt.format(-Math.floor(ms / size), unit)
  }
  return 'just now'
}
