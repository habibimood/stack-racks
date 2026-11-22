import { formatChange, formatRate, shortMonth, shortMonthYear, throughLabel } from './insights'

it('formats savings rates from basis points', () => {
  expect(formatRate(2345)).toBe('23.5%')
  expect(formatRate(7625)).toBe('76.3%')
  expect(formatRate(10000)).toBe('100.0%')
  expect(formatRate(4)).toBe('0.0%')
  expect(formatRate(0)).toBe('0.0%')
  expect(formatRate(-3334)).toBe('-33.3%')
  expect(formatRate(-45)).toBe('-0.5%')
  expect(formatRate(-4)).toBe('0.0%')
  expect(formatRate(null)).toBe('—')
})

it('formats month-over-month changes', () => {
  expect(formatChange(12)).toBe('+12%')
  expect(formatChange(-8)).toBe('-8%')
  expect(formatChange(0)).toBe('0%')
  expect(formatChange(null)).toBe('New')
})

it('names months briefly', () => {
  expect(shortMonth('2026-11')).toBe('Nov')
  expect(shortMonthYear('2027-01')).toBe('Jan 2027')
})

it('labels the compared days', () => {
  expect(throughLabel('2026-11', 22)).toBe('Nov 1–22')
  expect(throughLabel('2026-10', 22)).toBe('Oct 1–22')
  expect(throughLabel('2027-02', 31)).toBe('Feb 1–28')
  expect(throughLabel('2026-11', 1)).toBe('Nov 1')
  expect(throughLabel('2026-11', null)).toBeNull()
})
