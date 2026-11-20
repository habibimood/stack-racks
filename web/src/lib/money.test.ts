import { formatCents } from './money'

describe('formatCents', () => {
  it.each([
    [0, '$0.00'],
    [1, '$0.01'],
    [5, '$0.05'],
    [99, '$0.99'],
    [100, '$1.00'],
    [1005, '$10.05'],
    [123456, '$1,234.56'],
    [-123456, '-$1,234.56'],
    [-1, '-$0.01'],
    [100000000000, '$1,000,000,000.00'],
    // Largest safe integer: still exact, no float rounding.
    [Number.MAX_SAFE_INTEGER, '$90,071,992,547,409.91'],
  ])('formats %i as %s', (cents, want) => {
    expect(formatCents(cents)).toBe(want)
  })

  it('adds a plus sign on request', () => {
    expect(formatCents(2500, { plusSign: true })).toBe('+$25.00')
    expect(formatCents(-2500, { plusSign: true })).toBe('-$25.00')
    expect(formatCents(0, { plusSign: true })).toBe('$0.00')
  })

  it('rejects fractional or unsafe amounts', () => {
    expect(() => formatCents(1.5)).toThrow(RangeError)
    expect(() => formatCents(Number.NaN)).toThrow(RangeError)
    expect(() => formatCents(2 ** 60)).toThrow(RangeError)
  })
})
