import { currentMonth, formatDay, formatMonth, isMonth, monthRange, shiftMonth } from './month'

describe('month', () => {
  it('validates YYYY-MM', () => {
    expect(isMonth('2026-11')).toBe(true)
    for (const bad of ['2026-13', '2026-00', '2026-1', '26-11', '', null, undefined, '2026-11-01']) {
      expect(isMonth(bad)).toBe(false)
    }
  })

  it('shifts across year boundaries', () => {
    expect(shiftMonth('2026-01', -1)).toBe('2025-12')
    expect(shiftMonth('2025-12', 1)).toBe('2026-01')
    expect(shiftMonth('2026-11', -23)).toBe('2024-12')
    expect(shiftMonth('2026-11', 0)).toBe('2026-11')
  })

  it('formats and reads the current month in local time', () => {
    expect(formatMonth('2026-11')).toBe('November 2026')
    expect(formatMonth('2027-01')).toBe('January 2027')
    expect(currentMonth(new Date(2026, 0, 31, 23, 59))).toBe('2026-01')
  })

  it("gives a month's first and last day, leap years included", () => {
    expect(monthRange('2026-11')).toEqual(['2026-11-01', '2026-11-30'])
    expect(monthRange('2024-02')).toEqual(['2024-02-01', '2024-02-29'])
    expect(monthRange('2026-12')).toEqual(['2026-12-01', '2026-12-31'])
  })

  it('formats a calendar day without shifting time zones', () => {
    expect(formatDay('2026-11-03')).toBe('Tue, Nov 3')
  })
})
