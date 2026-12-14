import { useEffect, useState } from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import { movieService } from '../../services/movieApi'
import analyticsService from '../../services/analyticsService'
import { formatCurrency } from '../../utils/formatters'
import { getWeekRange, getPreviousWeekRange, getWeekDisplayString, getDayName } from '../../utils/dateUtils'
import MetricCard from '../../components/admin/dashboard/MetricCard'
import MetricCardSkeleton from '../../components/admin/dashboard/MetricCardSkeleton'
import RevenueTrendChart from '../../components/admin/dashboard/RevenueTrendChart'
import TopMoviesList from '../../components/admin/dashboard/TopMoviesList'
import MovieStatsGrid from '../../components/admin/dashboard/MovieStatsGrid'

export default function DashboardPage() {
  const user = JSON.parse(localStorage.getItem('adminUser'))

  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)

  const [metrics, setMetrics] = useState({
    revenue: 0,
    tickets: 0,
    bookings: 0,
    avgPrice: 0,
    prevRevenue: 0,
    prevTickets: 0,
    prevBookings: 0,
    prevAvgPrice: 0,
    revenueChange: 0,
    ticketsChange: 0,
    bookingsChange: 0,
    avgPriceChange: 0,
  })

  const [topMovies, setTopMovies] = useState([])
  const [dailyData, setDailyData] = useState([])
  const [movieStats, setMovieStats] = useState({
    total: 0,
    by_status: { showing: 0, upcoming: 0, ended: 0 },
  })

  const [weekRange, setWeekRange] = useState({ startDate: '', endDate: '' })

  useEffect(() => {
    fetchDashboardData().then()
  }, [])

  const calculateChange = (current, previous) => {
    if (previous === 0) return current > 0 ? 100 : 0
    return ((current - previous) / previous) * 100
  }

  const fetchDashboardData = async () => {
    try {
      setLoading(true)
      setError(null)

      const thisWeek = getWeekRange()
      const prevWeek = getPreviousWeekRange()

      setWeekRange(thisWeek)

      const [thisWeekMovies, current, previous, dailyRevenue, movieStatsData] = await Promise.all([
        analyticsService.getRevenueByMovie(thisWeek.startDate, thisWeek.endDate, 5),
        analyticsService.getTotalRevenue(thisWeek.startDate, thisWeek.endDate),
        analyticsService.getTotalRevenue(prevWeek.startDate, prevWeek.endDate),
        analyticsService.getRevenueByTime(thisWeek.startDate, thisWeek.endDate, 7),
        movieService.getMovieStats(),
      ])

      processMetrics(thisWeekMovies, current.data, previous.data, dailyRevenue, movieStatsData)
    } catch (err) {
      console.error('Error fetching dashboard data:', err)
      setError('Failed to load dashboard data')
    } finally {
      setLoading(false)
    }
  }

  const processMetrics = (thisWeekMovies, current, previous, dailyRevenue, movieStatsData) => {
    setMetrics({
      revenue: current.total_revenue,
      tickets: current.total_tickets,
      bookings: current.total_bookings,
      avgPrice: current.avg_ticket_price,
      prevRevenue: previous.total_revenue,
      prevTickets: previous.total_tickets,
      prevBookings: previous.total_bookings,
      prevAvgPrice: previous.avg_ticket_price,
      revenueChange: calculateChange(current.total_revenue, previous.total_revenue),
      ticketsChange: calculateChange(current.total_tickets, previous.total_tickets),
      bookingsChange: calculateChange(current.total_bookings, previous.total_bookings),
      avgPriceChange: calculateChange(current.avg_ticket_price, previous.avg_ticket_price),
    })

    if (thisWeekMovies.success && thisWeekMovies.data) {
      setTopMovies(thisWeekMovies.data.slice(0, 5))
    }

    if (dailyRevenue.success && dailyRevenue.data) {
      const chartData = dailyRevenue.data
        .map((item) => ({
          day: getDayName(item.time_period),
          date: item.time_period,
          revenue: item.total_revenue,
        }))
        .sort((a, b) => new Date(a.date) - new Date(b.date))
      setDailyData(chartData)
    }

    if (movieStatsData.data) {
      const statsArray = movieStatsData.data
      const transformed = {
        total: 0,
        by_status: {
          showing: 0,
          upcoming: 0,
          ended: 0,
        },
      }

      statsArray.forEach((stat) => {
        const status = (stat.Status || stat.status || '').toLowerCase()
        const count = stat.Count || stat.count || 0
        transformed.total += count

        if (status === 'showing') {
          transformed.by_status.showing = count
        } else if (status === 'upcoming') {
          transformed.by_status.upcoming = count
        } else if (status === 'ended') {
          transformed.by_status.ended = count
        }
      })

      setMovieStats(transformed)
    }
  }

  if (!user) return null

  return (
    <AdminLayout>
      <div className="max-w-[1400px] mx-auto">
        <div className="bg-white border border-gray-200 rounded-xl p-4 sm:p-6 mb-8 shadow-sm">
          <div className="flex flex-col sm:flex-row sm:justify-between sm:items-center gap-4">
            <div>
              <h1 className="m-0 mb-2 text-2xl sm:text-3xl font-bold text-gray-900 tracking-tight">
                Chào mừng trở lại, {user.fullName?.firstName || user.email}!
              </h1>
              <p className="m-0 text-gray-500 text-sm">
                {weekRange.startDate
                  ? getWeekDisplayString(weekRange.startDate, weekRange.endDate)
                  : 'Loading...'}
              </p>
            </div>
            {!loading && (
              <div className="text-left sm:text-right text-gray-500 text-sm">
                <div className="font-medium text-gray-900">{user.email}</div>
                {user.fullName && (
                  <div className="mt-1">
                    {user.fullName.firstName} {user.fullName.lastName}
                  </div>
                )}
              </div>
            )}
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6 mb-8">
          {loading ? (
            <>
              <MetricCardSkeleton />
              <MetricCardSkeleton />
              <MetricCardSkeleton />
              <MetricCardSkeleton />
            </>
          ) : (
            <>
              <MetricCard
                title="Tổng doanh thu"
                value={metrics.revenue}
                change={metrics.revenueChange}
                icon="💰"
                formatValue={formatCurrency}
              />
              <MetricCard
                title="Vé đã bán"
                value={metrics.tickets}
                change={metrics.ticketsChange}
                icon="🎫"
                formatValue={(v) => v.toLocaleString()}
              />
              <MetricCard
                title="Tổng số đặt vé"
                value={metrics.bookings}
                change={metrics.bookingsChange}
                icon="📊"
                formatValue={(v) => v.toLocaleString()}
              />
              <MetricCard
                title="Giá vé trung bình"
                value={metrics.avgPrice}
                change={metrics.avgPriceChange}
                icon="📈"
                formatValue={formatCurrency}
              />
            </>
          )}
        </div>

        <RevenueTrendChart data={dailyData} loading={loading} />

        <div className="grid grid-cols-1 md:grid-cols-[1.5fr_1fr] gap-6 mb-8">
          <TopMoviesList movies={topMovies} loading={loading} />
          <MovieStatsGrid stats={movieStats} loading={loading} />
        </div>
      </div>
    </AdminLayout>
  )
}
