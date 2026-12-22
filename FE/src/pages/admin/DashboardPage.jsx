import { useEffect, useState } from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import { currentStaff,has,roleNames } from '../../services/permissionService'
import { Link } from 'react-router-dom'
import { FiArrowRight } from 'react-icons/fi'
import { movieService } from '../../services/movieApi'
import Overview from '../../components/admin/reports/Overview'
import ReportFrame from '../../components/admin/reports/ReportFrame'
import { dashboardPeriod, dayLabel, number } from '../../components/admin/reports/reportUtils'

// Film catalogue counts are chain-wide and independent of the selected branch.
function Catalogue() {
  const [counts, setCounts] = useState(null)
  useEffect(() => {
    let active = true
    movieService.getMovieStats().then(({ data }) => {
      if (!active || !Array.isArray(data)) return
      const stats = { total: 0 }
      data.forEach(row => {
        const key = String(row.Status || row.status).toLowerCase()
        stats[key] = Number(row.Count ?? row.count ?? 0)
        stats.total += stats[key]
      })
      setCounts(stats)
    }).catch(() => { /* Catalogue availability does not determine sales totals. */ })
    return () => { active = false }
  }, [])
  if (!counts) return null
  return <section className="report-box flex flex-wrap items-center gap-x-6 gap-y-2 text-sm text-slate-600">
    <h3 className="text-slate-800">Kho phim toàn hệ thống</h3>
    <span>{number(counts.total)} phim</span>
    <span>Đang chiếu <b>{number(counts.showing || 0)}</b></span>
    <span>Sắp chiếu <b>{number(counts.upcoming || 0)}</b></span>
    <span>Đã kết thúc <b>{number(counts.ended || 0)}</b></span>
  </section>
}

export default function DashboardPage() {
  const staff=currentStaff()
  if(!has('report_view')) return <AdminLayout><section className="bg-white border p-6 rounded-xl space-y-4">
    <h1 className="text-xl font-bold">Xin chào, {staff.name}</h1>
    <p>{roleNames[staff.role]} · {staff.branches.map(b=>b.code+' – '+b.name).join(', ')}</p>
    <p>Chọn chức năng trên thanh điều hướng để bắt đầu.</p>
  </section></AdminLayout>
  const { previous, ...period } = dashboardPeriod()
  return <ReportFrame title="Tổng quan kinh doanh"
    subtitle={`7 ngày gần nhất · ${dayLabel(period.startDate)} – ${dayLabel(period.endDate)}`}>
    {(filters, choose) => <>
      <Overview scope={{ ...filters, ...period }} previous={previous} choose={choose} />
      <div className="flex justify-end">
        <Link to="/admin/revenue" state={{ period }} className="inline-flex items-center gap-2 text-sm font-semibold text-blue-700 hover:underline">
          Xem báo cáo chi tiết <FiArrowRight />
        </Link>
      </div>
      <Catalogue />
    </>}
  </ReportFrame>
}
