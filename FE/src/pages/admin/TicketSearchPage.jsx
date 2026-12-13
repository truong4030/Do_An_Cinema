import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { FaSearch, FaTicketAlt, FaCheckCircle } from 'react-icons/fa'
import AdminLayout from '../../components/admin/AdminLayout'
import TicketModal from '../../components/admin/TicketModal'
import { bookingService } from '../../services/bookingService'
import { showtimeService } from '../../services/showtimeApi'
import { concessionService, money, errorText } from '../../services/concessionService'
import { canPrintFood, orderLabels, showtimeText } from '../../utils/printTicket'

const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms))
export default function TicketSearchPage(){
 const [params]=useSearchParams()
 const [type,setType]=useState('booking_id'),[value,setValue]=useState(params.get('bookingId')||'')
 const [showtimes,setShowtimes]=useState([]),[tickets,setTickets]=useState([]),[summaries,setSummaries]=useState({})
 const [loading,setLoading]=useState(false),[error,setError]=useState(''),[success,setSuccess]=useState('')
 const [modal,setModal]=useState(null),[marking,setMarking]=useState('')
 const generation=useRef(0)
 const refreshSummaries=async(list,seq)=>{
  const ids=[...new Set(list.map(t=>t.booking_id).filter(Boolean))]
  const result={}
  for(let i=0;i<ids.length;i+=200){
   const data=await concessionService.staffBatch(ids.slice(i,i+200))
   for(const item of data)result[item.booking_id]=item
  }
  if(generation.current===seq)setSummaries(result)
 }
 const search=async(searchType,raw,retry=false)=>{
  const query=raw.trim()
  if(!query){setError('Vui lòng nhập mã hoặc chọn suất chiếu');return}
  const seq=++generation.current
  setLoading(true);setError('');setSuccess('');setTickets([]);setSummaries({});setModal(null)
  try{
   let bookingId=searchType==='booking_id'?query:''
   if(searchType==='pickup_code')bookingId=(await concessionService.lookup(query)).booking_id
   let list=[]
   for(let i=0;i<(retry?6:1);i++){
    const res=await bookingService.searchTickets(bookingId,searchType==='showtime_id'?query:'',searchType==='ticket_id'?query:'')
    if(res.code!==200||!res.data)throw new Error('Không thể tìm kiếm vé')
    list=res.data.tickets||[]
    if(list.length||!retry||i===5)break
    await delay(500)
   }
   if(generation.current!==seq)return
   setTickets(list)
   if(!list.length){setError('Không tìm thấy vé');return}
   await refreshSummaries(list,seq)
  }catch(e){if(generation.current===seq)setError(errorText(e))}finally{if(generation.current===seq)setLoading(false)}
 }
 useEffect(()=>{
  let live=true
  showtimeService.getShowtimes(1,100,'','','','','scheduled','','').then(res=>{
   if(live&&res.success&&res.data)setShowtimes(Array.isArray(res.data)?res.data:res.data.data||[])
  }).catch(e=>{if(live)setError(errorText(e))})
  const id=params.get('bookingId')
  if(id)search('booking_id',id,true)
  return()=>{live=false;generation.current++}
  // Initial URL is handled only on mount, as in the original POS flow.
  // eslint-disable-next-line react-hooks/exhaustive-deps
 },[])
 const refresh=async()=>{
  setLoading(true);setError('')
  const seq=++generation.current
  try{await refreshSummaries(tickets,seq)}catch(e){setError(errorText(e))}finally{if(generation.current===seq)setLoading(false)}
 }
 const mark=async t=>{
  if(!window.confirm('Xác nhận đã soát vé ghế '+t.seat_row+t.seat_number+'?'))return
  setMarking(t.id);setError('');setSuccess('')
  try{
   const res=await bookingService.markTicketAsUsed(t.id)
   if(res.code!==200)throw new Error(res.message||'Không thể soát vé')
   setTickets(prev=>prev.map(item=>item.id===t.id?{...item,status:'USED'}:item))
   setSuccess('Đã đánh dấu vé ghế '+t.seat_row+t.seat_number+' là đã sử dụng.')
  }catch(e){setError(errorText(e))}finally{setMarking('')}
 }
 const groups=Object.values(tickets.reduce((map,t)=>{const key=t.booking_id||t.id;(map[key]||(map[key]=[])).push(t);return map},{}))
 const current=modal?groups.find(group=>group[0].booking_id===modal):null
 const control='w-full border border-gray-300 rounded-lg p-2.5 text-gray-900'
 const action='px-4 py-2 bg-blue-600 text-white rounded-lg disabled:bg-gray-300 disabled:cursor-not-allowed'
 return <AdminLayout><div className="space-y-5 text-gray-900">
  <header className="bg-white border rounded-xl p-5"><h1 className="font-bold text-2xl"><FaTicketAlt className="inline text-blue-600 mr-2"/>Xuất vé và phiếu bỏng nước</h1><p className="text-gray-600 mt-1">Tra cứu theo đơn đặt vé, in vé phim và phiếu nhận hàng riêng biệt.</p></header>
  {error&&<p role="alert" className="bg-red-50 text-red-700 p-3 rounded">{error}</p>}
  {success&&<p className="bg-green-50 text-green-700 p-3 rounded"><FaCheckCircle className="inline mr-2"/>{success}</p>}
  <form onSubmit={e=>{e.preventDefault();search(type,value)}} className="bg-white border rounded-xl p-5 grid md:grid-cols-3 gap-3 items-end">
   <label>Loại tìm kiếm<select className={control} value={type} onChange={e=>{setType(e.target.value);setValue('')}}><option value="booking_id">Mã đặt vé</option><option value="ticket_id">Mã vé / QR vé phim</option><option value="showtime_id">Suất chiếu</option><option value="pickup_code">Mã nhận bỏng nước</option></select></label>
   <label>{type==='showtime_id'?'Suất chiếu':'Mã cần tra cứu'}{type==='showtime_id'?<select className={control} value={value} onChange={e=>setValue(e.target.value)}><option value="">Chọn suất chiếu</option>{showtimes.map(st=><option key={st.id} value={st.id}>{st.movie?.title||'N/A'} – {showtimeText({showtime_start:st.start_time})}</option>)}</select>:<input className={control} value={value} onChange={e=>setValue(e.target.value)} placeholder="Nhập hoặc quét mã" autoComplete="off"/>}</label>
   <button disabled={loading} className={action}><FaSearch className="inline mr-2"/>{loading?'Đang tìm…':'Tìm kiếm'}</button>
  </form>
  {groups.length>0&&<div className="flex justify-between items-center gap-2"><h2 className="font-semibold text-lg">Kết quả: {groups.length} đơn · {tickets.length} vé</h2><button className="border rounded p-2 bg-white" disabled={loading} onClick={refresh}>Làm mới trạng thái</button></div>}
  {groups.map(group=>{
   const first=group[0],id=first.booking_id,summary=summaries[id],food=summary?.order
   const paid=summary?.paid&&summary.booking_status==='CONFIRMED'
   return <article key={id||first.id} className="bg-white border border-gray-200 rounded-xl p-5 space-y-4">
    <div className="flex flex-wrap justify-between gap-2"><div><p className="text-xs text-gray-500">Mã đặt vé</p><code className="text-blue-700 break-all select-all">{id||'Không xác định'}</code><h3 className="font-bold text-lg mt-2">{first.movie_title}</h3><p className="text-sm">{showtimeText(summary)} · Phòng {summary?.room_number??'—'} · {first.booking_type==='ONLINE'?'Đặt online':'Tại quầy'}</p></div><span className={'h-fit px-3 py-1 rounded-full text-sm '+(paid?'bg-green-100 text-green-700':'bg-amber-100 text-amber-800')}>{paid?'Đã thanh toán':summary?'Chưa xác nhận thanh toán':'Chưa kiểm tra được'}</span></div>
    <section className="border rounded-lg overflow-hidden"><h4 className="bg-gray-50 px-3 py-2 font-semibold">Vé xem phim ({group.length})</h4>{group.map(t=><div key={t.id} className="flex flex-wrap justify-between items-center gap-2 p-3 border-t"><div><b>Ghế {t.seat_row}{t.seat_number}</b> · {t.seat_type}{summary?.seat_prices?.[t.seat_id]!=null?' · '+money(summary.seat_prices[t.seat_id]):''}<p className="text-xs text-gray-500 break-all select-all">{t.id}</p></div><div className="flex items-center gap-2"><span className={t.status==='USED'?'text-gray-600':'text-green-700'}>{t.status==='USED'?'Đã sử dụng':'Chưa sử dụng'}</span>{t.status!=='USED'&&<button className="border rounded px-3 py-1 disabled:opacity-50" disabled={!paid||!!marking||loading} onClick={()=>mark(t)}>Soát vé</button>}</div></div>)}</section>
    <section className="border rounded-lg p-4 bg-amber-50"><h4 className="font-bold mb-2">Bỏng nước</h4>{!summary?<p className="text-red-700">Chưa tải được thông tin bỏng nước. Hãy làm mới.</p>:!food?.total?<p>Không mua bỏng nước.</p>:<>
     {food.items.map(i=><div className="flex justify-between gap-3" key={i.product_id}><span>{i.quantity} × {i.name}</span><b>{money(i.quantity*i.unit_price)}</b></div>)}
     <p className="mt-2">Trạng thái: <b>{orderLabels[food.status]||food.status}</b></p>
     {canPrintFood(summary)&&<p className="text-sm break-all">Mã nhận hàng: <code className="select-all">{food.pickup_code}</code></p>}
    </>}</section>
    {summary&&<div className="grid sm:grid-cols-2 gap-2 text-sm"><p>Tiền vé: <b>{money(summary.original_amount)}</b></p><p>Tiền bỏng nước: <b>{money(food?.total)}</b></p><p>Voucher {summary.voucher_code||''}: <b>−{money(summary.discount_amount)}</b></p><p className="font-bold">{paid?'Tổng đã thanh toán':'Tổng đơn'}: {money(summary.total_amount)}</p><p>Yêu cầu in vé: {summary.movie_requests} · Bỏng nước: {summary.concession_requests}</p><p>Lần yêu cầu in cuối: {summary.last_requested_at?showtimeText({showtime_start:summary.last_requested_at}):'Chưa in'}</p></div>}
    <button disabled={!id||loading} onClick={()=>setModal(id)} className={action}>Xem trước / In vé</button>
   </article>
  })}
  <TicketModal tickets={current||[]} summary={modal?summaries[modal]:null} isOpen={!!current} onClose={()=>setModal(null)} onPrinted={updated=>setSummaries(prev=>({...prev,[updated.booking_id]:updated}))}/>
 </div></AdminLayout>
}
