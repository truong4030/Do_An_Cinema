import { useEffect, useState } from 'react'
import { FaTimes, FaTicketAlt } from 'react-icons/fa'
import TicketQr from '../concession/TicketQr'
import { concessionService, money, errorText } from '../../services/concessionService'
import { printTickets, canPrintFood, orderLabels, showtimeText } from '../../utils/printTicket'

export default function TicketModal({ ticket, tickets, summary, isOpen, onClose, onPrinted, branchId, canIssue=false, canReprint=false }) {
 const list=tickets|| (ticket?[ticket]:[])
 const bookingId=list[0]?.booking_id
 const [details,setDetails]=useState(null),[error,setError]=useState(''),[busy,setBusy]=useState(false),[paper,setPaper]=useState('80mm')
 const [loading,setLoading]=useState(false)
 useEffect(()=>{
  if(!isOpen||!bookingId||!branchId)return
  let live=true
  setDetails(summary?.branch_id===branchId?summary:null);setError('');setLoading(true)
  concessionService.staffBooking(bookingId,branchId).then(data=>{if(data.branch_id!==branchId)throw new Error('Sai chi nhánh');if(live)setDetails(data)}).catch(e=>{if(live){setError(errorText(e));setDetails(null)}}).finally(()=>{if(live)setLoading(false)})
  return()=>{live=false}
 },[isOpen,bookingId,summary,branchId])
 if(!isOpen||!list.length||!branchId||list.some(t=>t.branch_id!==branchId))return null
 const food=details?.order
 const paid=details?.branch_id===branchId&&details?.paid&&details.booking_status==='CONFIRMED'
 const eligible=canPrintFood(details)
 const permitted=(mode,selected=list)=>{
  const allowed=printed=>printed?canReprint:canIssue
  const movie=mode==='CONCESSION'||selected.every(t=>allowed(details?.printed_ids?.includes(t.id)))
  return movie&&(mode==='MOVIE'||allowed(details?.concession_requests>0))
 }
 const doPrint=async(mode,selected=list)=>{
  if(!permitted(mode,selected)||!paid||busy||loading)return
  setBusy(true);setError('')
  try{
   await printTickets(selected,bookingId,mode,paper,branchId)
   const updated=await concessionService.staffBooking(bookingId,branchId)
   if(updated.branch_id!==branchId)throw new Error('Sai chi nhánh')
   setDetails(updated);onPrinted?.(updated)
  }catch(e){setError(errorText(e))}finally{setBusy(false)}
 }
 const button='px-3 py-2 rounded bg-blue-600 text-white disabled:bg-gray-300 disabled:cursor-not-allowed'
 return <div className="fixed inset-0 bg-black/50 flex items-center justify-center z-[9999] p-4" style={{zIndex:9999}}><div role="dialog" aria-modal="true" aria-label="Xem trước và in vé" className="bg-white rounded-xl shadow-xl max-w-3xl w-full max-h-[90vh] overflow-y-auto text-gray-900">
  <div className="sticky top-0 bg-white border-b flex justify-between items-center p-4"><h3 className="font-bold text-lg">Xem trước vé và phiếu nhận bỏng nước</h3><button onClick={onClose} disabled={busy} aria-label="Đóng"><FaTimes/></button></div>
  <div className="p-5 space-y-4">
   <p className="text-center text-blue-700 text-2xl font-bold">HQ Cinema</p>
   <p className="text-center font-semibold">{list[0].branch_code} – {list[0].branch_name}</p>
   {details?.branch_address&&<p className="text-center text-sm">{details.branch_address}</p>}
   {!canIssue&&!canReprint&&<p className="text-amber-700">Bạn chỉ có quyền tra cứu, không có quyền in vé.</p>}
   <p className="text-sm break-all">Mã đặt vé: {bookingId}</p>
   <p><b>{list[0].movie_title}</b> · {showtimeText(details)} · Phòng {details?.room_number??'—'}</p>
   {loading&&<p>Đang kiểm tra thông tin đơn và thanh toán…</p>}
   {error&&<p role="alert" className="bg-red-50 text-red-700 p-3 rounded">{error}</p>}
   <section className="border rounded-lg p-4"><h4 className="font-bold mb-2">Vé xem phim ({list.length})</h4>
   {list.map(t=><div key={t.id} className="border-t py-3 flex justify-between gap-3 items-center"><div className="min-w-0"><b>Ghế {t.seat_row}{t.seat_number} · {t.seat_type}</b><p className="text-xs break-all">{t.id}</p><p className="text-sm">{t.status==='USED'?'Đã sử dụng':'Chưa sử dụng'}{details?.seat_prices?.[t.seat_id]!=null?' · '+money(details.seat_prices[t.seat_id]):''}</p></div><div className="flex flex-col items-center">{paid&&<TicketQr value={t.id} size={82} label="QR vé phim"/>}{(canIssue||canReprint)&&<button disabled={!permitted('MOVIE',[t])||!paid||busy||loading} className={button} onClick={()=>doPrint('MOVIE',[t])}>{details?.printed_ids?.includes(t.id)?'In lại vé này':'In vé này'}</button>}</div></div>)}
   </section>
   <section className="border rounded-lg p-4 bg-amber-50"><h4 className="font-bold mb-2">Phiếu nhận bỏng nước</h4>
   {!details?<p>Chưa xác minh được đơn bỏng nước.</p>:!food?.total?<p>Không mua bỏng nước.</p>:<>
   {food.items.map(i=><div key={i.product_id} className="flex justify-between gap-3"><span>{i.quantity} × {i.name}</span><b>{money(i.unit_price*i.quantity)}</b></div>)}
   <p className="mt-2">Tổng bỏng nước: <b>{money(food.total)}</b></p>
   <p>Trạng thái: <b>{orderLabels[food.status]||food.status}</b></p>
   {eligible?<div className="break-all mt-2"><TicketQr value={food.pickup_code} size={120} label="QR nhận bỏng nước"/><p>Mã nhận: <code className="select-all">{food.pickup_code}</code></p></div>:<p className="text-sm text-gray-600">Không phát hành mã nhận hàng khi đơn chưa đủ điều kiện hoặc đã nhận.</p>}
   </>}
   </section>
   {details&&<section className="text-sm border rounded-lg p-4 space-y-1"><p>Tiền vé: {money(details.original_amount)}</p><p>Giảm voucher {details.voucher_code||''}: −{money(details.discount_amount)}</p><p>Tiền bỏng nước: {money(food?.total)}</p><p className="font-bold">{paid?'Tổng đã thanh toán':'Tổng đơn'}: {money(details.total_amount)}</p><p>Yêu cầu in vé: {details.movie_requests} · Phiếu bỏng nước: {details.concession_requests}</p>{!paid&&<p className="text-red-600">Chưa xác nhận thanh toán, không thể in.</p>}</section>}
   {(canIssue||canReprint)&&<><label className="block">Khổ giấy <select className="border rounded p-2 ml-2" value={paper} onChange={e=>setPaper(e.target.value)}><option value="80mm">In nhiệt 80 mm – liên tiếp, đường cắt</option><option value="A4">A4 – mỗi phiếu một trang</option></select></label>
   <p className="text-xs text-gray-600">In toàn bộ tạo một vé cho mỗi ghế và tối đa một phiếu bỏng nước cho đơn. Mã nhận không thay đổi khi in lại. In không đánh dấu đã giao.</p>
   <div className="flex flex-wrap gap-2">
   <button className={button} disabled={!permitted(eligible?'ALL':'MOVIE')||!paid||busy||loading||(!eligible&&!!food?.total)} onClick={()=>doPrint(eligible?'ALL':'MOVIE')}><FaTicketAlt className="inline mr-1"/>In toàn bộ</button>
   <button className={button} disabled={!permitted('MOVIE')||!paid||busy||loading} onClick={()=>doPrint('MOVIE')}>In vé phim</button>
   <button className={button} disabled={!permitted('CONCESSION')||!eligible||busy||loading} onClick={()=>doPrint('CONCESSION')}>In phiếu bỏng nước</button>
   </div></>}
   <div className="mt-2">
   <button className="border rounded px-3 py-2" disabled={busy} onClick={onClose}>Đóng</button>
   </div>
  </div></div></div>
}
