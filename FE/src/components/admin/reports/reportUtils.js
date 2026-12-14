import { getLastDaysRange } from '../../../utils/dateUtils'

export const dayLabel = date => date.split('-').reverse().join('/')
export const number = value => Number(value).toLocaleString('vi-VN')
export const percent = (value, total) => total > 0
  ? (100 * value / total).toLocaleString('vi-VN', { maximumFractionDigits: 1 }) + '%'
  : '—'

export function defaultBranch(branches, saved) {
  if (branches.length === 1) return branches[0].id
  return branches.some(b => b.id === saved) ? saved : ''
}

export function dashboardPeriod(today = new Date()) {
  const { startDate, endDate } = getLastDaysRange(7, today)
  const previous = new Date(startDate)
  previous.setUTCDate(previous.getUTCDate() - 1)
  return { startDate, endDate, previous: getLastDaysRange(7, previous) }
}

export function groupPeriod({ startDate, endDate }) {
  const days = (Date.parse(endDate) - Date.parse(startDate)) / 86400000 + 1
  return days <= 45 ? 'day' : days <= 730 ? 'month' : 'year'
}

// The API only returns periods with receipts. Fill the calendar, including
// empty months between two payments and the first partial month of a range.
export function chartPeriods(rows, scope) {
  const group = groupPeriod(scope)
  const byDate = new Map(rows.map(row => [row.time_period, row]))
  const date = new Date(scope.startDate)
  if (group !== 'day') date.setUTCDate(1)
  if (group === 'year') date.setUTCMonth(0)
  const series = []
  while (date <= Date.parse(scope.endDate)) {
    const key = date.toISOString().slice(0, 10)
    const entry = byDate.get(key)
    const [year, month, day] = key.split('-')
    const label = group === 'day' ? day + '/' + month : group === 'month' ? month + '/' + year : year
    series.push({
      key, label,
      ticket: entry?.ticket_revenue ?? 0,
      food: entry?.concession_revenue ?? 0,
      total: entry?.total_revenue ?? 0,
      discount: entry?.voucher_discount ?? 0,
      tickets: entry?.total_tickets ?? 0,
      bookings: entry?.total_bookings ?? 0,
    })
    if (group === 'day') date.setUTCDate(date.getUTCDate() + 1)
    else if (group === 'month') date.setUTCMonth(date.getUTCMonth() + 1)
    else date.setUTCFullYear(date.getUTCFullYear() + 1)
  }
  return series
}
