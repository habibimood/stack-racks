import { describe, expect, it } from 'vitest'

import { formatAgo } from './relative-time'

describe('formatAgo', () => {
  const now = Date.parse('2026-11-21T12:00:00Z')
  const ago = (ms: number) => formatAgo(new Date(now - ms).toISOString(), now)

  it('rounds down to the largest whole unit', () => {
    expect(ago(30_000)).toBe('just now')
    expect(ago(5 * 60_000)).toBe('5 minutes ago')
    expect(ago(90 * 60_000)).toBe('1 hour ago')
    expect(ago(26 * 3_600_000)).toBe('yesterday')
    expect(ago(3 * 86_400_000)).toBe('3 days ago')
  })
})
