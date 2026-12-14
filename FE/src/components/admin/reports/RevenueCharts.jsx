import {has} from '../../../services/permissionService'
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { FiChevronRight } from 'react-icons/fi'
import { formatCurrency as money } from '../../../utils/formatters'
import { number, percent } from './reportUtils'

function tickMoney(value) {
  if (value < 1000000) return number(value)
  const divisor = value >= 1e9 ? 1e9 : 1e6
  const amount = (value / divisor).toLocaleString('vi-VN', { maximumFractionDigits: 2 })
  return amount + (divisor === 1e9 ? ' tỷ' : ' tr')
}

function Key() {
  return <div className="flex flex-wrap items-center gap-4 text-xs text-slate-600">
    <span className="flex items-center gap-1.5"><i className="bg-blue-600 w-2.5 h-2.5 rounded-sm" />Vé sau giảm</span>
    <span className="flex items-center gap-1.5"><i className="bg-teal-500 w-2.5 h-2.5 rounded-sm" />Bỏng nước</span>
  </div>
}

function PeriodTooltip({ active, payload }) {
  const item = payload?.[0]?.payload
  if (!active || !item) return null
  return <div className="rounded-lg border bg-white p-3 shadow-lg text-xs leading-6">
    <strong>{item.label} · {money(item.total)}</strong>
    {has('report_ticket')&&<p className="text-blue-700">Vé sau giảm {money(item.ticket)}</p>}
    {has('report_food')&&<p className="text-teal-700">Bỏng nước {money(item.food)}</p>}
  </div>
}

export function Trend({ series }) {
  return <section className="report-box">
    <div className="flex flex-wrap items-center justify-between gap-3 mb-6">
      <h3>Doanh thu theo thời gian</h3>
      {has('report_ticket')&&has('report_food')&&<Key />}
    </div>
    {!series.some(r => r.total > 0) ? <p className="py-16 text-center text-slate-500 text-sm">
      Chưa có doanh thu trong kỳ này.
    </p> :
      <div className="h-56" role="img" aria-label="Doanh thu vé sau giảm và bỏng nước theo thời gian">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={series} margin={{ top: 6, right: 5, bottom: 0, left: -5 }} maxBarSize={48}>
            <CartesianGrid vertical={false} stroke="#e5ebf3" strokeDasharray="4 4" />
            <XAxis dataKey="label" tick={{ fontSize: 11, fill: '#536277' }} tickLine={false}
              axisLine={false} tickMargin={10} minTickGap={14} />
            <YAxis tickFormatter={tickMoney} tick={{ fontSize: 11, fill: '#536277' }}
              tickLine={false} axisLine={false} width={68} />
            <Tooltip cursor={{ fill: '#eff6ff' }} content={<PeriodTooltip />} />
            {has('report_ticket')&&has('report_food')?<><Bar dataKey="ticket"  fill="#2563eb" stackId="revenue" isAnimationActive={false} />
            <Bar dataKey="food" fill="#14b8a6" stackId="revenue" radius={[4, 4, 0, 0]} isAnimationActive={false} /></>:<Bar dataKey="total" fill="#2563eb" isAnimationActive={false}/>}
          </BarChart>
        </ResponsiveContainer>
      </div>}
  </section>
}

function Stack({ row, max }) {
  const width = amount => max ? (amount / max * 100) + '%' : '0%'
  return <div aria-hidden className="flex rounded-full h-2.5 overflow-hidden bg-slate-100">
    <div className="bg-blue-600" style={{ width: width(row.ticket_revenue) }} />
    <div className="bg-teal-500" style={{ width: width(row.concession_revenue) }} />
  </div>
}

export function Breakdown({ total }) {
  const data = [
    ['Tiền vé gốc', total.gross_ticket_revenue],
    ['Giảm giá voucher', -total.voucher_discount || 0],
    ['Vé sau giảm', total.ticket_revenue, 'text-blue-700'],
    ['Bỏng nước', total.concession_revenue, 'text-teal-700'],
  ]
  return <section className="report-box">
    <h3>Cơ cấu doanh thu</h3>
    <div className="my-5"><Stack row={total} max={total.total_revenue} /></div>
    <dl className="space-y-3.5 text-sm">
      {data.map(([label, value, color]) => <div key={label} className="flex flex-wrap justify-between gap-1">
        <dt className={color || 'text-slate-600'}>{label}</dt>
        <dd className="font-semibold">{money(value)}</dd>
      </div>)}
      <div className="flex flex-wrap justify-between gap-1 border-t pt-4 font-bold">
        <dt>Thực thu</dt><dd>{money(total.total_revenue)}</dd>
      </div>
    </dl>
  </section>
}

export function BranchComparison({ rows, choose, selected }) {
  const max = Math.max(0, ...rows.map(r => r.total_revenue))
  const total = rows.reduce((sum, r) => sum + r.total_revenue, 0)
  return <section className="report-box">
    <div className="flex flex-wrap gap-3 items-center justify-between">
      <h3>{selected ? 'Doanh thu tại chi nhánh' : 'So sánh chi nhánh'}</h3>
      {has('report_ticket')&&has('report_food')&&<Key />}
    </div>
    <div className="divide-y mt-2 max-h-96 overflow-auto">
      {rows.map(r => <div key={r.branch_id} className="py-4 last:pb-1">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-2 text-sm">
          {selected ? <strong>{r.branch_code} · {r.branch_name}</strong> :
            <button onClick={() => choose(r.branch_id)}
              className="inline-flex items-center text-left font-semibold text-blue-700 hover:underline">
              {r.branch_code} · {r.branch_name}<FiChevronRight className="ml-1 shrink-0" />
            </button>}
          <span className="font-bold">{money(r.total_revenue)}
            {!selected && total > 0 && <span className="font-normal text-slate-500"> · {percent(r.total_revenue, total)}</span>}
          </span>
        </div>
        {has('report_ticket')&&has('report_food')&&<Stack row={r} max={max} />}
        <p className="text-xs text-slate-600 mt-2 leading-5">
          {number(r.total_bookings)} đơn {has('report_ticket')&&<>· {number(r.total_tickets)} vé · Vé sau giảm {money(r.ticket_revenue)}</>} {has('report_food')&&<>· Bỏng nước {money(r.concession_revenue)}</>}
        </p>
      </div>)}
    </div>
  </section>
}
