import { act } from 'react'
import { createRoot } from 'react-dom/client'
import apiClient from '../../../services/apiClient'
import { getReport } from '../../../services/analyticsService'
import { chartPeriods, defaultBranch, dashboardPeriod } from './reportUtils'
import ReportData from './ReportData'

jest.mock('../../../services/apiClient', () => ({ get: jest.fn() }))

const hq1 = '00000000-0000-4000-8000-000000000001'
const hq2 = '00000000-0000-4000-8000-000000000002'
const scope = {
  branchId: hq2, branchIds: [hq1, hq2],
  startDate: '2026-12-14', endDate: '2026-12-14', channel: 'OFFLINE', method: 'CASH',
}
const reply = (data, ids = [hq2]) => ({ data: { success: true, data, meta: { branch_ids: ids } } })

beforeEach(() => apiClient.get.mockReset())

test('a saved selection cannot restore an unassigned cinema', () => {
  expect(defaultBranch([{ id: hq2 }], hq1)).toBe(hq2)
  expect(defaultBranch([{ id: hq1 }, { id: hq2 }], hq2)).toBe(hq2)
  expect(defaultBranch([{ id: hq1 }, { id: hq2 }], 'old')).toBe('')
})

test('all branches uses server scope and omits an empty branch parameter', async () => {
  apiClient.get.mockResolvedValue(reply([], [hq2, hq1]))
  await getReport({ ...scope, branchId: '' }, 'by-branch')
  expect(apiClient.get.mock.calls[0][1].params).not.toHaveProperty('branch_id')
})

test('a change in report permissions cannot be mistaken for the selected scope', async () => {
  apiClient.get.mockResolvedValue(reply([], [hq1]))
  await expect(getReport(scope, 'by-movie')).rejects.toThrow('Phạm vi chi nhánh')
  await expect(getReport({ ...scope, branchId: '' }, 'by-branch')).rejects.toThrow('Phạm vi chi nhánh')
})

test('movie drill-down keeps payment filters, dates and the selected branch', async () => {
  apiClient.get.mockResolvedValue(reply([]))
  const signal = new AbortController().signal
  await getReport(scope, 'by-showtime', { movie_id: 'movie', offset: 20, limit: 21 }, signal)
  expect(apiClient.get).toHaveBeenCalledWith('/analytics/revenue/by-showtime', {
    signal, params: {
      branch_id: hq2, movie_id: 'movie', offset: 20, limit: 21, booking_type: 'OFFLINE',
      payment_method: 'CASH', start_date: '2026-12-14', end_date: '2026-12-14',
    },
  })
})

test('occupancy and inventory never send payment filters and stock has no date window', async () => {
  apiClient.get.mockResolvedValue(reply([]))
  await getReport(scope, 'occupancy')
  await getReport(scope, 'inventory')
  expect(apiClient.get.mock.calls.map(([path, { params }]) => [path, params])).toEqual([
    ['/analytics/occupancy', { branch_id: hq2, start_date: '2026-12-14', end_date: '2026-12-14' }],
    ['/analytics/inventory', { branch_id: hq2 }],
  ])
})

test('dashboard compares two consecutive seven-day periods at Vietnam midnight', () => {
  expect(dashboardPeriod(new Date('2026-12-13T17:00:00Z'))).toEqual({
    startDate: '2026-12-08', endDate: '2026-12-14',
    previous: { startDate: '2026-12-01', endDate: '2026-12-07' },
  })
})

test('a partial first month and empty calendar months are both visible', () => {
  const months = chartPeriods([
    { time_period: '2027-02-01', total_revenue: 92000, ticket_revenue: 65000, concession_revenue: 27000 },
    { time_period: '2026-12-01', total_revenue: 10000 },
  ], { startDate: '2026-12-18', endDate: '2027-02-09' })
  expect(months.map(row => [row.label, row.total])).toEqual([
    ['12/2026', 10000], ['01/2027', 0], ['02/2027', 92000],
  ])
  expect(months[2].ticket + months[2].food).toBe(92000)
})

test('chart requests load the remaining rows after a full page', async () => {
  apiClient.get.mockResolvedValueOnce(reply(Array(1000).fill({}))).mockResolvedValueOnce(reply([{}]))
  const rows = await getReport(scope, 'time', { limit: 1000, group_by: 'year' })
  expect(rows).toHaveLength(1001)
  expect(apiClient.get.mock.calls[1][1].params).toMatchObject({ offset: 1000, branch_id: hq2 })
})

test('an old response cannot replace the result after switching cinema', async () => {
  global.IS_REACT_ACT_ENVIRONMENT = true
  const host = document.createElement('div')
  const root = createRoot(host)
  let finishFirst
  apiClient.get.mockImplementationOnce(() => new Promise(resolve => { finishFirst = resolve }))
    .mockResolvedValueOnce(reply({ total_revenue: 92000 }))
  const render = branchId => act(async () => {
    root.render(<ReportData scope={{ ...scope, branchId }} requests={{ total: ['total'] }}>
      {({ total }) => <p>{total.total_revenue}</p>}
    </ReportData>)
  })
  try {
    await render(hq1)
    await render(hq2)
    expect(apiClient.get.mock.calls[0][1].signal.aborted).toBe(true)
    expect(host.textContent).toBe('92000')
    await act(async () => finishFirst(reply({ total_revenue: 1 }, [hq1])))
    expect(host.textContent).toBe('92000')
  } finally {
    await act(async () => root.unmount())
    delete global.IS_REACT_ACT_ENVIRONMENT
  }
})
