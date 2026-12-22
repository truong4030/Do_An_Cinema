import { useEffect, useRef } from 'react'
import { FiX } from 'react-icons/fi'
import { formatCurrency as money } from '../../utils/formatters'
import ReportTable, { showColumns } from './reports/ReportTable'
import { dayLabel, number } from './reports/reportUtils'

export default function ShowtimeRevenueModal({ movie, scope, onClose }) {
  const dialog = useRef(null)
  useEffect(() => {
    const element = dialog.current
    element.showModal()
    return () => element.close()
  }, [])

  return <dialog ref={dialog} aria-labelledby="showtime-title" onCancel={onClose}
    onClick={e => { if (e.target === dialog.current) onClose() }}
    className="m-auto rounded-2xl w-[96%] max-w-6xl max-h-[88vh] overflow-auto bg-slate-50 text-slate-900">
    <div className="p-4 sm:p-6">
      <div className="flex items-start gap-4 justify-between mb-5">
        <div>
          <h2 id="showtime-title" className="text-xl font-bold">{movie.movie_title}</h2>
          <p className="mt-2 text-sm text-slate-600">
            {dayLabel(scope.startDate)} – {dayLabel(scope.endDate)} · {number(movie.total_tickets)} vé · {money(movie.total_revenue)}
          </p>
        </div>
        <button type="button" onClick={onClose} aria-label="Đóng chi tiết suất chiếu" className="report-input">
          <FiX />
        </button>
      </div>
      <ReportTable title="Suất chiếu có doanh thu trong kỳ" scope={scope}
        note="Tiền và vé tính theo bộ lọc thanh toán. Tỷ lệ lấp đầy tính trên toàn bộ ghế của từng suất."
        report="by-showtime" params={{ movie_id: movie.movie_id }} rowKey={r => r.showtime_id}
        columns={[...showColumns, ['Vé trong kỳ', r => number(r.total_tickets)], ['Doanh thu', r => money(r.total_revenue)]]} />
    </div>
  </dialog>
}
