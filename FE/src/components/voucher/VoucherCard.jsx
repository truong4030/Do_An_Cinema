import { money, voucherLabel, voucherScopeLabel } from '../../services/voucherService'

const statusLabels = {
  AVAILABLE: 'Có thể sử dụng', USED: 'Đã sử dụng', RESERVED: 'Đang giữ',
  EXPIRED: 'Hết hạn', UNAVAILABLE: 'Ngừng áp dụng',
}

export default function VoucherCard({ voucher: v, action }) {
  return (
    <article className="rounded-xl bg-gray-900 border border-gray-800 overflow-hidden shadow-lg hover:border-red-600/70 hover:-translate-y-1 transition-all duration-300">
      <div className="border-l-4 border-red-500 p-5">
        <div className="flex justify-between items-start gap-3">
          <span className="text-red-400 font-bold text-2xl">Giảm {voucherLabel(v)}</span>
          <span className="text-xs bg-gray-800 px-2 py-1 rounded text-gray-300">{v.code}</span>
        </div>
        <h3 className="mt-3 font-semibold text-lg text-white">{v.name}</h3>
        <p className="mt-1 text-sm text-gray-300">{v.description}</p>
        <ul className="text-sm text-gray-400 mt-3 space-y-1">
          <li>Phạm vi: {voucherScopeLabel(v)}</li>
          <li>Đơn tối thiểu: {money(v.min_order_amount)}</li>
          <li>Tối thiểu {v.min_ticket_quantity} vé{v.max_discount > 0 && ' · Giảm tối đa '+money(v.max_discount)}</li>
          {v.target_type === 'NEW_CUSTOMER' && <li>Dành cho đơn đặt vé đầu tiên</li>}
          <li>HSD: {new Date(v.end_at).toLocaleString('vi-VN')}</li>
          {v.claim_status ? <li>{statusLabels[v.claim_status] || v.claim_status}</li> :
           <li>Còn {Math.max(0,v.total_quantity-v.claimed_quantity)} lượt nhận</li>}
        </ul>
        {action && <div className="pt-4 mt-4 border-t border-dashed border-gray-700">{action}</div>}
      </div>
    </article>
  )
}
