import { useState } from 'react'
import { FiChevronLeft, FiChevronRight } from 'react-icons/fi'
import { formatCurrency as money } from '../../../utils/formatters'
import { dayLabel, number } from './reportUtils'
import ReportData from './ReportData'

export const salesColumns = [
  ['Đơn', r => number(r.total_bookings)],
  ['Vé', r => number(r.total_tickets)],
  ['Giảm giá', r => money(r.voucher_discount)],
  ['Vé sau giảm', r => money(r.ticket_revenue)],
  ['Bỏng nước', r => money(r.concession_revenue)],
  ['Thực thu', r => <strong>{money(r.total_revenue)}</strong>],
]

export const showColumns = [
  ['Chi nhánh', r => r.branch_code + ' · ' + r.branch_name],
  ['Phòng', r => r.room_number],
  ['Suất chiếu', r => r.showtime_time + ' · ' + dayLabel(r.showtime_date)],
  ['Ghế bán / có thể bán', r => number(r.sold_seats) + ' / ' + number(r.sellable_seats)],
  ['Lấp đầy', r => r.sellable_seats ? number(r.occupancy_rate) + '%' : '—'],
]

export function Table({ label, columns, rows, rowKey }) {
  if (!rows.length) return <p className="py-8 text-sm text-center text-slate-500">Chưa có dữ liệu phù hợp.</p>
  return <div className="mt-4 overflow-x-auto rounded-lg border border-slate-100" tabIndex={0}>
    <table aria-label={label}>
      <thead><tr>{columns.map(([name]) => <th key={name} scope="col">{name}</th>)}</tr></thead>
      <tbody>
        {rows.map((row, i) => <tr key={rowKey ? rowKey(row) : i}>
          {columns.map(([name, render]) => <td key={name} data-column={name}>{render(row)}</td>)}
        </tr>)}
      </tbody>
    </table>
  </div>
}

const size = 20

// Fetch one extra row to detect the next page without a separate count query.
export default function ReportTable({ scope, report, params, title, note, columns, rowKey }) {
  const [page, setPage] = useState(0)
  const query = { ...params, limit: size + 1, offset: page * size }
  return <section className="report-box">
    <h3>{title}</h3>
    {note && <p className="mt-1 text-sm text-slate-500">{note}</p>}
    <ReportData scope={scope} requests={{ rows: [report, query] }}>
      {({ rows }) => <>
        <Table label={title} columns={columns} rows={rows.slice(0, size)} rowKey={rowKey} />
        {(page > 0 || rows.length > size) && <div className="flex justify-end items-center gap-4 mt-4 text-sm">
          <button type="button" aria-label="Trang trước" disabled={!page} className="report-input disabled:opacity-40"
            onClick={() => setPage(page - 1)}><FiChevronLeft /></button>
          <span>Trang {page + 1}</span>
          <button type="button" aria-label="Trang sau" disabled={rows.length <= size} className="report-input disabled:opacity-40"
            onClick={() => setPage(page + 1)}><FiChevronRight /></button>
        </div>}
      </>}
    </ReportData>
  </section>
}
