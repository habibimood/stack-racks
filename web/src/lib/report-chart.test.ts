import { budgetHeat, formatShare, HEAT, heatLabel, mixHex, toSlices, UNCATEGORIZED_COLOR } from './report-chart'

const cat = (id: number, name: string, color: string) => ({
  id, name, color, kind: 'expense' as const, plaid_primary: null, custom: false, default_name: null, budget_group: 'wants' as const, icon: 'category',
})

describe('toSlices', () => {
  it('sorts largest first, shares only drawable amounts, and labels uncategorized', () => {
    const slices = toSlices([
      { category: cat(1, 'Food', '#f59e0b'), amount_cents: 2500, transaction_count: 3 },
      { category: null, amount_cents: 7500, transaction_count: 1 },
      // Refunds exceeded spending: listed, but not drawable.
      { category: cat(2, 'Travel', '#14b8a6'), amount_cents: -1000, transaction_count: 2 },
    ])
    expect(slices.map((s) => [s.name, s.color, s.share])).toEqual([
      ['Uncategorized', UNCATEGORIZED_COLOR, 0.75],
      ['Food', '#f59e0b', 0.25],
      ['Travel', '#14b8a6', 0],
    ])
    expect(slices[0].key).toBe('uncategorized')
    expect(slices[1].categoryId).toBe(1)
  })

  it('handles nothing to draw', () => {
    expect(toSlices([])).toEqual([])
    expect(toSlices([{ category: cat(1, 'Food', '#000000'), amount_cents: 0, transaction_count: 0 }])[0].share).toBe(0)
  })
})

describe('formatShare', () => {
  it('rounds to whole percent', () => {
    expect(formatShare(0)).toBe('0%')
    expect(formatShare(0.004)).toBe('<1%')
    expect(formatShare(0.125)).toBe('13%')
    expect(formatShare(1)).toBe('100%')
  })
})

describe('budgetHeat', () => {
  it('is grey without a budget', () => {
    const h = budgetHeat(5000, null)
    expect(h).toEqual({ status: 'none', fill: HEAT.noBudget, ratio: null })
    expect(heatLabel(h)).toBe('No budget')
  })

  it('shades green under budget, brighter the further under', () => {
    const near = budgetHeat(9500, 10000)
    const far = budgetHeat(1000, 10000)
    expect(near.status).toBe('under')
    expect(heatLabel(near)).toBe('95% of budget')
    expect(far.fill).toBe(HEAT.under) // ≥50% under is full green
    expect(near.fill).not.toBe(HEAT.neutral) // never fully neutral
    expect(budgetHeat(10000, 10000).status).toBe('under') // exactly on budget is not over
  })

  it('is always clearly red over budget', () => {
    const slightly = budgetHeat(10100, 10000)
    expect(slightly.status).toBe('over')
    expect(slightly.fill).toBe(mixHex(HEAT.neutral, HEAT.over, 0.35))
    expect(budgetHeat(20000, 10000).fill).toBe(HEAT.over)
    expect(heatLabel(budgetHeat(15000, 10000))).toBe('150% of budget')
  })

  it('treats any spending against a $0 budget as over', () => {
    const h = budgetHeat(1, 0)
    expect(h.status).toBe('over')
    expect(heatLabel(h)).toBe('Over budget')
    expect(budgetHeat(0, 0).status).toBe('under')
  })
})

describe('mixHex', () => {
  it('mixes channels linearly', () => {
    expect(mixHex('#000000', '#ffffff', 0)).toBe('#000000')
    expect(mixHex('#000000', '#ffffff', 1)).toBe('#ffffff')
    expect(mixHex('#000000', '#ff8800', 0.5)).toBe('#804400')
  })
})
