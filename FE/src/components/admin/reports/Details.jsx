import {has} from '../../../services/permissionService'
import {Export} from './ReportTable'
import { useState } from 'react'
import { FiChevronRight } from 'react-icons/fi'
import { formatCurrency as money } from '../../../utils/formatters'
import ShowtimeRevenueModal from '../ShowtimeRevenueModal'
import { groupPeriod, chartPeriods, number } from './reportUtils'
import { Trend } from './RevenueCharts'
import ReportData from './ReportData'
import ReportTable, { Table, salesColumns, showColumns } from './ReportTable'

export function TimeDetails({ scope }) {
  const group = groupPeriod(scope)
  return <ReportData scope={scope} requests={{ time: ['time', { group_by: group, limit: 1000 }] }}>
    {({ time }) => {
      const series = chartPeriods(time, scope)
      return <>
        {has('report_export')&&<Export scope={scope} report="time" params={{group_by:group,limit:1000}} title="Xuất Excel theo thời gian (tối đa 1.000 kỳ)"/>}
        <Trend series={series} />
        <section className="report-box">
          <h3>Chi tiết theo {group === 'day' ? 'ngày' : group === 'month' ? 'tháng' : 'năm'}</h3>
          <Table label="Doanh thu theo thời gian" rows={series.slice().reverse()} rowKey={r => r.key}
            columns={[
              ['Kỳ', r => group === 'day' ? r.key.split('-').reverse().join('/') : r.label],
              ['Đơn', r => number(r.bookings)], ['Vé', r => number(r.tickets)],
              ['Giảm giá', r => money(r.discount)], ['Vé sau giảm', r => money(r.ticket)],
              ['Bỏng nước', r => money(r.food)], ['Thực thu', r => <strong>{money(r.total)}</strong>],
            ]} />
        </section>
      </>
    }}
  </ReportData>
}

export function BranchDetails({ scope, choose }) {
  return <ReportTable scope={scope} report="by-branch" title="Doanh thu theo chi nhánh"
    rowKey={r => r.branch_id} columns={[
      ['Chi nhánh', r => scope.branchId ? r.branch_code + ' · ' + r.branch_name :
        <button className="text-blue-700 hover:underline" onClick={() => choose(r.branch_id)}>
          {r.branch_code} · {r.branch_name}
        </button>],
      ...salesColumns, ['Giá vé TB', r => money(r.avg_ticket_price)],
    ]} />
}

export function FilmDetails({ scope }) {
  const [movie, setMovie] = useState(null)
  return <>
    <ReportTable scope={scope} report="by-movie" title="Doanh thu theo phim"
      note="Chọn tên phim để xem từng suất chiếu." rowKey={r => r.movie_id}
      columns={[
        ['Phim', r => <button onClick={() => setMovie(r)}
          className="inline-flex items-center gap-1 text-blue-700 hover:underline font-semibold">
          {r.movie_title} <FiChevronRight /></button>],
        ...salesColumns,
      ]} />
    <ReportTable scope={scope} report="by-room" title="Doanh thu theo phòng"
      columns={[[ 'Chi nhánh', r => r.branch_code ], ['Phòng', r => r.room_number], ...salesColumns]} />
    <ReportTable scope={scope} report="by-genre" title="Doanh thu theo thể loại"
      note="Mỗi phim được tính vào thể loại đầu tiên đã ghi nhận."
      columns={[[ 'Thể loại', r => r.genre ], ['Phim', r => number(r.movie_count)], ...salesColumns]} />
    {movie && <ShowtimeRevenueModal scope={scope} movie={movie} onClose={() => setMovie(null)} />}
  </>
}

export const channels = { ONLINE: 'Trực tuyến', OFFLINE: 'Tại quầy' }
export const methods = { CASH: 'Tiền mặt', BANK_TRANSFER: 'Chuyển khoản' }

export function SaleDetails({ scope }) {
  return <>
    <ReportTable scope={scope} report="by-channel" title="Kênh bán vé"
      columns={[[ 'Kênh', r => channels[r.booking_type] || r.booking_type ], ...salesColumns]} />
    <ReportTable scope={scope} report="by-method" title="Phương thức thanh toán"
      columns={[[ 'Hình thức', r => methods[r.payment_method] || r.payment_method ], ...salesColumns]} />
    <ReportTable scope={scope} report="by-product" title="Bỏng nước đã bán"
      columns={[
        ['Sản phẩm', r => r.product_name], ['Đơn', r => number(r.total_bookings)],
        ['Số lượng', r => number(r.quantity)], ['Doanh thu', r => money(r.concession_revenue)],
      ]} />
    <ReportTable scope={scope} report="by-voucher" title="Hiệu quả mã giảm giá"
      columns={[[ 'Mã', r => r.voucher_code || 'Chưa có mã' ], ...salesColumns]} />
  </>
}

export function Operations({ scope }) {
  return <>
    <ReportTable scope={scope} report="occupancy" title="Tỷ lệ lấp đầy theo suất chiếu"
      note="Tính theo ngày chiếu, bao gồm cả suất chưa bán vé." rowKey={r => r.showtime_id}
      columns={[...showColumns.slice(0, 1), ['Phim', r => r.movie_title], ...showColumns.slice(1)]} />
    <ReportTable scope={scope} report="inventory" title="Tồn kho bỏng nước hiện tại"
      note="Số liệu tại thời điểm tải, độc lập với khoảng ngày đã chọn."
      columns={[
        ['Chi nhánh', r => r.branch_code], ['Sản phẩm', r => r.product_name], ['Giá bán', r => money(r.price)],
        ['Tồn kho', r => number(r.stock)], ['Tình trạng', r => !r.active ? 'Ngừng bán' :
          r.stock > 0 ? 'Còn hàng' : <strong className="text-amber-700">Hết hàng</strong>],
      ]} />
  </>
}
