import { centsToInput, formatCents, formatDollarsCompact, parseDollars } from './money'

describe('parseDollars', () => {
  it.each([
    ['500', 50000],
    ['500.00', 50000],
    ['$1,234.5', 123450],
    ['0.07', 7],
    ['.5', 50],
    ['12.', 1200],
    [' 0 ', 0],
    ['0.1', 10],
    // 0.1 + 0.2 style float traps never happen: integer math only.
    ['19.99', 1999],
  ])('parses %s as %i cents', (input, want) => {
    expect(parseDollars(input)).toBe(want)
  })

  it.each(['', '$', '.', '-5', '1.234', 'abc', '1,23', '12a', '99999999999999'])('rejects %j', (input) => {
    expect(parseDollars(input)).toBeNull()
  })
})

describe('centsToInput and formatDollarsCompact', () => {
  it('round-trips through parseDollars', () => {
    for (const c of [0, 7, 1999, 50000, 123456]) expect(parseDollars(centsToInput(c))).toBe(c)
    expect(centsToInput(50000)).toBe('500.00')
  })

  it('labels axes in compact whole dollars', () => {
    expect(formatDollarsCompact(123456)).toBe('$1.2K')
    expect(formatDollarsCompact(50000)).toBe('$500')
    expect(formatDollarsCompact(0)).toBe('$0')
  })
})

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
