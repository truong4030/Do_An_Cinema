import { getLastDaysRange, getLastMonthsRange, getWeekRange, getPreviousWeekRange } from './dateUtils'

test('the Monday boundary follows Vietnam time even when UTC is still Sunday', () => {
  const midnight = new Date('2026-12-13T17:00:00Z')
  expect(getWeekRange(midnight)).toEqual({ startDate: '2026-12-14', endDate: '2026-12-20' })
  expect(getPreviousWeekRange(midnight)).toEqual({ startDate: '2026-12-07', endDate: '2026-12-13' })
})

test('last seven calendar days includes today once', () => {
  expect(getLastDaysRange(7, new Date('2026-12-14T05:00:00Z')))
    .toEqual({ startDate: '2026-12-08', endDate: '2026-12-14' })
})

test('a month ending March 31 does not overflow into April', () => {
  expect(getLastMonthsRange(1, new Date('2026-03-31T06:00:00Z')))
    .toEqual({ startDate: '2026-03-01', endDate: '2026-03-31' })
})
