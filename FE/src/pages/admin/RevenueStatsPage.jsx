import { useState } from 'react'
import { useLocation } from 'react-router-dom'
import { getLastDaysRange, getLastMonthsRange, getLastYearsRange } from '../../utils/dateUtils'
import ReportFrame from '../../components/admin/reports/ReportFrame'
import Overview from '../../components/admin/reports/Overview'
import { dayLabel } from '../../components/admin/reports/reportUtils'
import {
  BranchDetails, TimeDetails, FilmDetails, SaleDetails, Operations, channels, methods,
} from '../../components/admin/reports/Details'

import {has} from '../../services/permissionService'
const panels = [
  ['Tổng quan', Overview],
  ['Chi nhánh', BranchDetails],
  ['Thời gian', TimeDetails],
  ['Phim và suất chiếu', FilmDetails],
  ['Bán hàng', SaleDetails],
  ['Vận hành', Operations],
]

const presets = [
  ['Hôm nay', () => getLastDaysRange(1)],
  ['7 ngày', () => getLastDaysRange(7)],
  ['30 ngày', () => getLastDaysRange(30)],
  ['6 tháng', () => getLastMonthsRange(6)],
  ['1 năm', () => getLastYearsRange(1)],
]

function DateFilter({ period, onApply }) {
  const [draft, setDraft] = useState(period)
  const invalid = !draft.startDate || !draft.endDate || draft.startDate > draft.endDate
  const apply = range => {
    setDraft(range)
    onApply(range)
  }
  return <form onSubmit={e => { e.preventDefault(); if (!invalid) apply(draft) }}>
    <div className="flex flex-wrap gap-3 items-end">
      {[['startDate', 'Từ ngày'], ['endDate', 'Đến ngày']].map(([key, label]) =>
        <label key={key} className="flex flex-col gap-1.5 flex-1 text-xs text-slate-600 font-medium">
          {label}
          <input type="date" className="report-input w-full" required min="1000-01-01" max="9999-12-31"
            value={draft[key]} onChange={e => setDraft({ ...draft, [key]: e.target.value })} />
        </label>)}
      <button type="submit" disabled={invalid}
        className="rounded-lg bg-blue-700 text-white font-semibold px-5 h-10 hover:bg-blue-800 disabled:opacity-50">
        Áp dụng
      </button>
    </div>
    {invalid && <p role="alert" className="text-red-700 mt-2">Hãy chọn đủ hai ngày và đặt ngày kết thúc từ ngày bắt đầu trở đi.</p>}
    <div className="flex flex-wrap gap-1.5 mt-3">
      {presets.map(([label, getRange]) => {
        const range = getRange()
        const active = range.startDate === period.startDate && range.endDate === period.endDate
        return <button type="button" key={label} onClick={() => apply(getRange())} aria-pressed={active}
          className={'px-2 sm:px-3 py-1.5 font-medium rounded-lg text-xs ' +
            (active ? 'bg-blue-100 text-blue-800' : 'bg-slate-100 text-slate-600 hover:bg-slate-200')}>
          {label}
        </button>
      })}
    </div>
  </form>
}

function OptionFilter({ label, values, value, change }) {
  return <label className="flex flex-col flex-1 gap-1.5 text-xs text-slate-600 font-medium">
    {label}
    <select aria-label={label} value={value} onChange={e => change(e.target.value)} className="report-input">
      <option value="">Tất cả</option>
      {Object.entries(values).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
    </select>
  </label>
}

export default function RevenueStatsPage() {
  const { state } = useLocation()
  const [period, setPeriod] = useState(() => state?.period || getLastMonthsRange(6))
  const [tab, setTab] = useState(0)
  const [channel, setChannel] = useState('')
  const [method, setMethod] = useState('')
  const tabs=panels.filter(([,p])=>p===BranchDetails?has('report_compare'):p===FilmDetails?has('report_movie'):p!==Operations||has('report_movie')||has('report_food'))
  const Panel = tabs[tab][1]
  const operating = Panel === Operations
  const caption = operating ? 'Ngày chiếu' : 'Ngày thanh toán'
  return <ReportFrame title="Báo cáo doanh thu"
    subtitle={`${caption} · ${dayLabel(period.startDate)} – ${dayLabel(period.endDate)} · Giờ Việt Nam`}>
    {(filters, choose) => {
      const scope = { ...filters, ...period, ...(!operating && { channel, method }) }
      return <>
        <section className="report-box text-sm">
          <div className="flex flex-wrap items-start gap-4">
            <div className="flex-[1.5_1_460px] min-w-0">
              <DateFilter period={period} onApply={setPeriod} />
            </div>
            {!operating && <div className="flex flex-wrap flex-[1_1_320px] gap-3">
              <OptionFilter label="Kênh bán" values={channels} value={channel} change={setChannel} />
              <OptionFilter label="Thanh toán" values={methods} value={method} change={setMethod} />
            </div>}
          </div>
        </section>
        <nav aria-label="Loại báo cáo" className="flex flex-wrap gap-x-5 gap-y-1 border-b border-slate-200">
          {tabs.map(([title], i) => <button type="button" key={title} aria-current={tab === i ? 'page' : undefined}
            className={'py-2.5 text-sm font-semibold border-b-2 ' + (tab === i
              ? 'border-blue-700 text-blue-700' : 'border-transparent text-slate-500 hover:text-slate-800')}
            onClick={() => setTab(i)}>{title}</button>)}
        </nav>
        <Panel key={JSON.stringify(scope)} scope={scope} choose={choose} />
      </>
    }}
  </ReportFrame>
}
