import { byDate, calendarWeeks, cadenceLabel, whatIf, type Bill, type BillEntry } from './recurring'

describe('calendarWeeks', () => {
  it('lays a month out Sunday first', () => {
    const weeks = calendarWeeks('2026-11') // Nov 1, 2026 is a Sunday
    expect(weeks).toHaveLength(5)
    expect(weeks[0][0]).toBe('2026-11-01')
    expect(weeks[4]).toEqual(['2026-11-29', '2026-11-30', null, null, null, null, null])
  })

  it('pads the first week', () => {
    const weeks = calendarWeeks('2027-02') // Feb 1, 2027 is a Monday
    expect(weeks[0].slice(0, 2)).toEqual([null, '2027-02-01'])
    expect(weeks.flat().filter(Boolean)).toHaveLength(28)
  })
})

it('groups entries by date', () => {
  const e = (date: string, name: string) => ({ date, name }) as BillEntry
  const m = byDate([e('2026-11-05', 'a'), e('2026-11-05', 'b'), e('2026-11-09', 'c')])
  expect(m.get('2026-11-05')?.map((x) => x.name)).toEqual(['a', 'b'])
  expect(m.get('2026-11-09')).toHaveLength(1)
})

it('adds up ticked bills', () => {
  const b = (id: string, monthly: number, yearly: number) => ({ id, monthly_cents: monthly, yearly_cents: yearly }) as Bill
  const bills = [b('a', 1599, 19188), b('b', 108, 1300), b('c', 5000, 60000)]
  expect(whatIf(bills, new Set(['a', 'b']))).toEqual({ count: 2, monthly: 1707, yearly: 20488 })
  expect(whatIf(bills, new Set())).toEqual({ count: 0, monthly: 0, yearly: 0 })
})

it('names cadences', () => {
  expect(cadenceLabel('biweekly')).toBe('Every 2 weeks')
  expect(cadenceLabel('semiannual')).toBe('Every 6 months')
})
