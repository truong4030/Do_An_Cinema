import {has} from '../../../services/permissionService'
import { FiCreditCard, FiFilm, FiShoppingBag, FiTag } from 'react-icons/fi'
import { formatCurrency as money } from '../../../utils/formatters'
import { chartPeriods, groupPeriod, number } from './reportUtils'
import { BranchComparison, Breakdown, Trend } from './RevenueCharts'
import {Export} from './ReportTable'
import ReportData from './ReportData'

function Stats({ total, previous }) {
  const metrics = [
    ['total_revenue', 'Tổng doanh thu', FiCreditCard, money],
    ['total_tickets', 'Vé đã bán', FiFilm, number],
    ['total_bookings', 'Đơn đã thanh toán', FiShoppingBag, number],
    ['avg_ticket_price', 'Giá vé trung bình', FiTag, money],
  ]
  return <div className="report-kpis">
    {metrics.filter(([key])=>total[key]!=null).map(([field, label, Icon, format], index) => {
      const before = previous?.[field]
      const change = before ? ((total[field] - before) / before) * 100 : null
      const delta = change === null ? (total[field] ? 'Kỳ trước chưa phát sinh' : 'Cả hai kỳ đều bằng 0') :
        change.toLocaleString('vi-VN', { maximumFractionDigits: 1, signDisplay: 'exceptZero' }) + '%'
      return <section key={field} className="report-box" style={index === 0 ? { background: '#173c81', color: 'white' } : undefined}>
        <div className={'flex gap-2 items-center justify-between text-sm font-medium ' + (index ? 'text-slate-600' : 'text-blue-100')}>
          {label}<Icon className="shrink-0" size={16} aria-hidden />
        </div>
        <p className="mt-2 text-[clamp(17px,2.5cqw,28px)] font-bold tracking-tight break-words">{format(total[field])}</p>
        {previous && <p className={'mt-2 text-xs ' + (index ? 'text-slate-500' : 'text-blue-100')}>
          {change === null ? delta : <><strong>{delta}</strong> so với 7 ngày trước</>}
        </p>}
      </section>
    })}
  </div>
}

export default function Overview({ scope, choose, previous }) {
  const requests = {
    total: ['total'],
    time: ['time', { group_by: groupPeriod(scope), limit: 1000 }],
    ...(has('report_compare')&&{branches:['by-branch',{limit:1000}]}),
  }
  if (previous) {
    requests.previous = ['total', {}, previous]
    if(has('report_movie')) requests.movies = ['by-movie', { limit: 5 }]
  }
  return <ReportData scope={scope} requests={requests}>
    {({ total, time, branches, previous: before, movies }) => <>
      <Export scope={scope} report="total" title="Xuất tổng quan Excel"/>
      <Stats total={total} previous={before} />
      <div className={has('report_ticket')&&has('report_food')?'report-split':''}>
        <Trend series={chartPeriods(time, scope)} />
        {has('report_ticket')&&has('report_food')&&<Breakdown total={total} />}
      </div>
      <div className={movies ? 'report-split' : ''}>
        {branches&&<BranchComparison rows={branches} choose={choose} selected={scope.branchId} />}
        {movies && <section className="report-box">
          <h3>5 phim có doanh thu cao nhất</h3>
          {!movies.length && <p className="mt-5 text-sm text-slate-500">Chưa có phim bán vé trong kỳ.</p>}
          <ol className="mt-2 divide-y text-sm">
            {movies.map((movie, i) => <li key={movie.movie_id} className="flex gap-3 py-3 items-center">
              <span className="font-semibold text-slate-400">{i + 1}</span>
              <div className="min-w-0 flex-1">
                <p className="font-semibold truncate" title={movie.movie_title}>{movie.movie_title}</p>
                <span className="text-xs text-slate-500">{number(movie.total_tickets)} vé</span>
              </div>
              <strong>{money(movie.total_revenue)}</strong>
            </li>)}
          </ol>
        </section>}
      </div>
    </>}
  </ReportData>
}
