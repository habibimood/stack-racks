import { DEFAULT_ICON, ICON_GROUPS, ICONS, iconLabel, iconOf, searchIcons } from './category-icons'

describe('category icons', () => {
  it('has no duplicates and only Material Symbols-shaped names', () => {
    const all = ICON_GROUPS.flatMap((g) => g.icons)
    expect(new Set(all).size).toBe(all.length)
    for (const i of all) expect(i).toMatch(/^[a-z0-9_]{1,50}$/)
    expect(ICONS.has(DEFAULT_ICON)).toBe(true)
  })

  it('falls back to the generic icon for unknown names', () => {
    expect(iconOf('restaurant')).toBe('restaurant')
    expect(iconOf('not_an_icon')).toBe('category')
    expect(iconOf(undefined)).toBe('category')
  })

  it('labels and searches by words, including the group', () => {
    expect(iconLabel('local_gas_station')).toBe('Local gas station')
    expect(searchIcons('gas').flatMap((g) => g.icons)).toEqual(['local_gas_station'])
    expect(searchIcons('  ')).toBe(ICON_GROUPS)
    expect(searchIcons('getting around car').flatMap((g) => g.icons)).toEqual(['directions_car', 'car_repair'])
    expect(searchIcons('qqq')).toEqual([])
  })
})
