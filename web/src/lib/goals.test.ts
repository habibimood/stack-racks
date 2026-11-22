import { draftOf, goalInput, goalPercent, moved, paceOf, type Goal } from './goals'

function goal(o: Partial<Goal> = {}): Goal {
  return {
    id: 1, name: 'Trip', target_cents: 200000, target_month: null, priority: 1, completed_at: null,
    saved_cents: 50000, remaining_cents: 150000, monthly_needed_cents: null, projected_month: null, on_track: null,
    ...o,
  }
}

it('measures progress', () => {
  expect(goalPercent(goal())).toBe(25)
  expect(goalPercent(goal({ saved_cents: 300000 }))).toBe(100)
})

describe('pace', () => {
  it('reads dated goals', () => {
    const dated = { target_month: '2027-04', monthly_needed_cents: 50084 }
    expect(paceOf(goal({ ...dated, projected_month: '2027-03', on_track: true }))).toEqual({
      tone: 'good',
      text: 'On track for March 2027. Needs $500.84 a month to reach it by April 2027.',
    })
    expect(paceOf(goal({ ...dated, projected_month: '2027-06', on_track: false })).text).toMatch(
      /^Behind: at your pace, reached June 2027\./,
    )
    expect(paceOf(goal({ ...dated, on_track: false })).text).toMatch(/^No recent contributions\. Needs \$500\.84/)
  })

  it('reads undated goals', () => {
    expect(paceOf(goal({ projected_month: '2027-06' }))).toEqual({ tone: 'neutral', text: 'At your pace, reached June 2027.' })
    expect(paceOf(goal()).text).toBe('No recent contributions to project from.')
  })
})

it('turns the form into a request', () => {
  expect(goalInput({ name: ' Trip ', amount: '2,000', month: '' })).toEqual({
    body: { name: 'Trip', target_cents: 200000, target_month: null },
  })
  expect(goalInput({ name: 'Trip', amount: '1500.5', month: '2027-06' })).toEqual({
    body: { name: 'Trip', target_cents: 150050, target_month: '2027-06' },
  })
  expect(goalInput({ name: ' ', amount: '5', month: '' })).toEqual({ error: 'Give the goal a name.' })
  expect(goalInput({ name: 'X', amount: '0', month: '' })).toHaveProperty('error')
  expect(goalInput({ name: 'X', amount: 'lots', month: '' })).toHaveProperty('error')
  expect(draftOf(goal({ target_month: '2027-06' }))).toEqual({ name: 'Trip', amount: '2000.00', month: '2027-06' })
})

it('reorders by swapping neighbors', () => {
  const gs = [goal({ id: 1 }), goal({ id: 2 }), goal({ id: 3 })]
  expect(moved(gs, 1, -1)).toEqual([2, 1, 3])
  expect(moved(gs, 2, 1)).toEqual([1, 2, 3])
})
