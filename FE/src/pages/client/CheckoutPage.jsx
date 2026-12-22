import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams, Link } from 'react-router-dom'
import ConcessionPicker from '../../components/concession/ConcessionPicker'
import Header from '../../components/Header'
import { voucherService, money, voucherLabel, voucherScopeLabel, errorText } from '../../services/voucherService'

export default function CheckoutPage(){
 const {bookingId}=useParams(),navigate=useNavigate()
 const [data,setData]=useState(null),[selected,setSelected]=useState(''),[draft,setDraft]=useState('')
 const [modal,setModal]=useState(false),[error,setError]=useState(''),[busy,setBusy]=useState(false)
 const [cartSaved,setCartSaved]=useState(false)
 const [now,setNow]=useState(Date.now())
 useEffect(()=>{let live=true;voucherService.checkout(bookingId).then(d=>{if(live){if(d.booking.checkout_status==='CONFIRMED'&&d.booking.status==='PENDING'){navigate('/booking/'+bookingId+'/payment',{replace:true});return}setData(d)}}).catch(e=>live&&setError(errorText(e)));return()=>{live=false}},[bookingId,navigate])
 useEffect(()=>{const timer=setInterval(()=>setNow(Date.now()),1000);return()=>clearInterval(timer)},[])
 const b=data?.booking
 const items=useMemo(()=>[...(data?.vouchers||[])].sort((a,b)=>b.discount_amount-a.discount_amount),[data])
 const best=items.find(v=>v.discount_amount>0&&!v.reason)
 const applied=items.find(v=>v.user_voucher_id===selected)
 const saving=applied?.discount_amount||0
 const food=Number(b?.concession_amount||0)
 const remaining=b?Math.max(0,Math.ceil((new Date(b.expires_at).getTime()-now)/1000)):0
 const expired=b&&(remaining===0||b.status!=='PENDING')
 const confirm=async()=>{
  setBusy(true);setError('')
  try{await voucherService.confirm(bookingId,selected);navigate('/booking/'+bookingId+'/payment',{replace:true})}
  catch(e){setError(errorText(e));try{setData(await voucherService.checkout(bookingId))}catch{}}
  finally{setBusy(false)}
 }
 const box='bg-gray-900 border border-gray-800 rounded-xl p-6'
 return <div className="min-h-screen bg-black text-white"><Header/><main className="max-w-6xl mx-auto px-4 py-8">
  <h1 className="text-2xl sm:text-3xl text-center font-bold">Xác nhận đơn đặt vé</h1>
  <div className="flex items-center justify-center gap-3 sm:gap-8 mt-6 mb-4 text-sm"><span className="text-green-400">✓ Chọn ghế</span><span className="text-gray-600">━━━━</span><span className="text-red-400 font-bold">② Xác nhận đơn</span><span className="text-gray-600">━━━━</span><span className="text-gray-400">③ Thanh toán</span></div>
  {error&&<p role="alert" className="bg-red-950 text-red-200 p-3 rounded mb-4">{error}</p>}
  {!b?(!error&&<p className="text-center text-gray-400">Đang tải đơn đặt vé...</p>):<>
   <div className="text-center bg-gray-900 rounded-lg p-3 mb-6 text-yellow-300">Thời gian giữ ghế còn lại: <strong>{String(Math.floor(remaining/60)).padStart(2,'0')}:{String(remaining%60).padStart(2,'0')}</strong>{expired&&' · Đơn không còn hiệu lực'}</div>
   <div className="grid lg:grid-cols-3 gap-6"><div className="lg:col-span-2 space-y-5">
    <section className={box}><h2 className="text-xl font-bold mb-4">Thông tin đặt vé</h2><div className="flex gap-5">
     {b.poster_url&&<img className="w-28 h-40 object-cover rounded-lg" src={b.poster_url} alt={b.movie_title}/>}
     <div className="space-y-2"><h3 className="font-bold text-lg">{b.movie_title}</h3><p className="text-gray-300">Suất chiếu: {new Date(b.start_time).toLocaleString('vi-VN')}</p><p>Rạp: {b.branch_name}</p><p>Phòng: {b.room_number}</p><p>Ghế ({b.seats.length}): {b.seats.map(s=>s.seat_number).join(', ')}</p></div>
    </div><div className="border-t border-gray-700 mt-4 pt-3 space-y-2">{b.seats.map(s=><div key={s.seat_number} className="flex justify-between text-sm"><span>{s.seat_number}</span><span>{money(s.price)}</span></div>)}</div></section>
    <section className={box}><h2 className="text-xl font-bold mb-3">Thông tin khách hàng</h2><p>{b.customer_name}</p><p className="text-gray-400">{b.email}</p></section>
    <ConcessionPicker bookingId={bookingId} disabled={expired||busy} onDirty={()=>setCartSaved(false)} onSaved={o=>{setData(d=>({...d,booking:{...d.booking,concession_amount:o.total}}));setCartSaved(true)}}/>
    <section className={box}><div className="flex justify-between items-center gap-3"><h2 className="text-xl font-bold">Mã giảm giá</h2><button type="button" disabled={expired} onClick={()=>{setDraft(selected);setModal(true)}} className="text-red-400 font-semibold disabled:opacity-50">Chọn voucher →</button></div>
    {applied?<div className="mt-4 bg-gray-800 rounded-lg p-4 border border-green-600"><b>{applied.code}</b><p className="text-green-400">Tiết kiệm {money(saving)}</p><button className="text-sm text-gray-300 underline mt-2" onClick={()=>setSelected('')}>Bỏ voucher</button></div>:<p className="mt-4 text-gray-400">Chưa chọn voucher. {best?'Mã '+best.code+' có thể giảm '+money(best.discount_amount)+'.':'Bạn có thể tiếp tục không dùng ưu đãi.'}</p>}
    {best&&!selected&&<button disabled={expired} onClick={()=>setSelected(best.user_voucher_id)} className="mt-3 text-green-400 font-semibold">★ Chọn ưu đãi tốt nhất</button>}
    </section>
   </div><aside className={box+' h-fit lg:sticky lg:top-6'}><h2 className="text-xl font-bold mb-5">Chi tiết thanh toán</h2>
    <div className="flex justify-between mb-3">Tiền vé <span>{money(b.original_amount)}</span></div><div className="flex justify-between mb-3">Bỏng nước <span>{money(food)}</span></div><div className="flex justify-between text-green-400 mb-4">Giảm giá <span>-{money(saving)}</span></div>
    <div className="border-t border-gray-700 pt-4 flex justify-between text-lg font-bold"><span>Tổng tiền</span><span className="text-red-400">{money(b.original_amount+food-saving)}</span></div>
    {!cartSaved&&<p className="text-yellow-300 text-sm mt-2">Lưu lựa chọn bỏng nước (kể cả khi không mua) trước khi thanh toán.</p>}
    {saving>0&&<p className="text-green-400 text-sm mt-3">Bạn tiết kiệm {money(saving)}. Đơn có ưu đãi thanh toán qua chuyển khoản VND.</p>}
    <button disabled={expired||busy||!b.seats.length||!cartSaved} onClick={confirm} className="w-full bg-red-600 hover:bg-red-700 disabled:bg-gray-700 mt-6 rounded-lg p-3 font-bold">{busy?'Đang xác nhận...':'Xác nhận & thanh toán'}</button>
    <Link to="/showtimes" className="block text-center text-gray-400 text-sm mt-4">Quay về lịch chiếu</Link>
   </aside></div>
  </>}
  {modal&&<div className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4" role="dialog" aria-modal="true" aria-label="Chọn voucher"><div className="w-full max-w-lg bg-gray-900 rounded-xl border border-gray-700 p-5">
   <div className="flex justify-between items-center mb-4"><h2 className="text-xl font-bold">Chọn mã giảm giá</h2><button aria-label="Đóng" onClick={()=>setModal(false)} className="text-gray-400 text-2xl">×</button></div>
   <div className="max-h-[55vh] overflow-auto space-y-3">{items.length===0&&<p className="text-gray-400">Bạn chưa lưu voucher nào.</p>}
    {items.map(v=><label key={v.user_voucher_id} className={'block p-4 rounded-lg border '+(v.reason?'border-gray-800 opacity-60':draft===v.user_voucher_id?'border-red-500 bg-red-950/20':'border-gray-700')}>
     <div className="flex items-center justify-between"><b>{v.code} · Giảm {voucherLabel(v)}</b><input type="radio" name="voucher" disabled={!!v.reason||!v.discount_amount} checked={draft===v.user_voucher_id} onChange={()=>setDraft(v.user_voucher_id)}/></div>
     <p className="text-xs text-gray-400 mt-1">{voucherScopeLabel(v)}</p><p className="text-sm text-gray-400 mt-2">{v.reason||('Tiết kiệm '+money(v.discount_amount))}</p>{v.user_voucher_id===best?.user_voucher_id&&<p className="text-xs text-green-400">★ Đề xuất tốt nhất</p>}</label>)}
    <label className="block p-3"><input type="radio" name="voucher" checked={!draft} onChange={()=>setDraft('')}/> Không dùng voucher</label>
   </div><button onClick={()=>{setSelected(draft);setModal(false)}} className="w-full bg-red-600 rounded-lg p-3 font-bold mt-4">Áp dụng voucher</button>
  </div></div>}
 </main></div>
}
