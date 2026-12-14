import {currentStaff} from '../../services/permissionService'
import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { FaArrowLeft, FaCheckCircle, FaFilm, FaTicketAlt } from 'react-icons/fa'
import AdminLayout from '../../components/admin/AdminLayout'
import ConcessionReceipt from '../../components/concession/ConcessionReceipt'
import SeatGrid from '../../components/SeatGrid'
import { cinemaService } from '../../services/cinemaService'
import { bookingService } from '../../services/bookingService'
import boxOfficeService from '../../services/boxOfficeService'
import { calculateBookingTotal } from '../../constants/seatConstants'
import { formatCurrency, formatDateTime } from '../../utils/formatters'
import { useLockedSeats } from '../../hooks/useLockedSeats'

const message=(err,fallback)=>err.response?.data?.message||err.response?.data?.error||err.message||fallback

export default function BoxOfficePage(){
  const navigate=useNavigate()
  const location=useLocation()
  const completed=location.state?.completedBooking
  const [branches,setBranches]=useState([])
  const [branchId,setBranchId]=useState('')
  const [branchLoading,setBranchLoading]=useState(true)
  const [branchError,setBranchError]=useState('')
  const [refreshBranches,setRefreshBranches]=useState(0)
  const [page,setPage]=useState(1)
  const [schedule,setSchedule]=useState(null)
  const [refreshSchedule,setRefreshSchedule]=useState(0)
  const [detail,setDetail]=useState(null)
  const [selected,setSelected]=useState([])
  const [loading,setLoading]=useState(false)
  const [error,setError]=useState('')
  const [result,setResult]=useState(null)
  const detailRequest=useRef(null)
  const submitting=useRef(false)
  const activeBranch=branches.find(b=>b.id===branchId)
  const {lockedSeats,bookedSeats,availabilityReady,availabilityError,fetchLockedSeats}=useLockedSeats(
    detail?.id,detail?.seats||[],selected,setSelected,
    !!detail&&!!activeBranch&&!branchLoading&&detail.branch_id===branchId&&!result,
    branchId,true
  )

  useEffect(()=>{
    const controller=new AbortController()
    setBranchLoading(true);setBranchError('')
    cinemaService.posBranches(controller.signal).then(rows=>{
      if(controller.signal.aborted)return
      setBranches(rows)
      setBranchId(prev=>rows.some(b=>b.id===prev)?prev:rows.length===1?rows[0].id:'')
    }).catch(err=>{
      if(controller.signal.aborted)return
      setBranches([]);setBranchId('');setBranchError(message(err,'Không thể tải chi nhánh.'))
    }).finally(()=>{if(!controller.signal.aborted)setBranchLoading(false)})
    return()=>controller.abort()
  },[refreshBranches])

  useEffect(()=>{
    if(!completed?.booking?.id)return
    let live=true
    bookingService.getBookingById(completed.booking.id).then(response=>{
      if(!live)return
      const b=response.data
      if(response.code!==200||b?.status!=='CONFIRMED'||b.booking_type!=='OFFLINE'||b.branch_id!==completed.showtime?.branch_id){
        setError('Chưa xác nhận được giao dịch đã thanh toán.');return
      }
      setResult({...completed,booking:b});setBranchId(b.branch_id)
    }).catch(err=>{if(live)setError(message(err,'Không thể kiểm tra giao dịch.'))})
    return()=>{live=false}
  },[completed])

  useEffect(()=>{
    if(!activeBranch||branchLoading||detail||result)return
    const controller=new AbortController()
    setSchedule(null);setLoading(true);setError('')
    cinemaService.posShowtimes(branchId,page,controller.signal).then(data=>{
      if(controller.signal.aborted)return
      if(data.showtimes.some(s=>s.branch_id!==branchId))throw new Error('Sai phạm vi chi nhánh')
      setSchedule(data)
    }).catch(err=>{if(!controller.signal.aborted)setError(message(err,'Không thể tải lịch chiếu.'))})
      .finally(()=>{if(!controller.signal.aborted)setLoading(false)})
    return()=>controller.abort()
  },[branchId,activeBranch,branchLoading,page,refreshSchedule,detail,result])

  useEffect(()=>()=>detailRequest.current?.abort(),[])
  function changeBranch(id){
    if(submitting.current)return
    detailRequest.current?.abort()
    setBranchId(id);setDetail(null);setSelected([]);setPage(1)
    setSchedule(null);setError('');setLoading(false);setResult(null)
  }
  function backToSchedule(){
    if(submitting.current)return
    detailRequest.current?.abort()
    setDetail(null);setSelected([]);setError('');setLoading(false);setRefreshSchedule(n=>n+1)
  }
  async function openShowtime(showtime){
    if(loading||!activeBranch||branchLoading||showtime.branch_id!==branchId)return
    detailRequest.current?.abort()
    const controller=new AbortController();detailRequest.current=controller
    setLoading(true);setError('')
    try{
      const d=await cinemaService.posBookingDetail(branchId,showtime.id,controller.signal)
      if(controller.signal.aborted)return
      if(d.id!==showtime.id||d.branch_id!==branchId||d.room?.branch_id!==branchId)throw new Error('Sai phạm vi chi nhánh')
      setDetail(d);setSelected([])
    }catch(err){if(!controller.signal.aborted)setError(message(err,'Không thể tải sơ đồ ghế.'))}
    finally{if(!controller.signal.aborted)setLoading(false)}
  }
  function selectSeat(seat){
    if(!availabilityReady||loading||!activeBranch||branchLoading||submitting.current||seat.status!=='AVAILABLE')return
    if(lockedSeats.some(s=>s.id===seat.id)||bookedSeats.some(s=>s.id===seat.id))return
    if(selected.some(s=>s.id===seat.id)){setSelected(prev=>prev.filter(s=>s.id!==seat.id));return}
    if(selected.length>=10){setError('Chỉ được chọn tối đa 10 ghế.');return}
    setSelected(prev=>[...prev,seat]);setError('')
  }
  async function confirmBooking(){
    if(submitting.current||loading||!availabilityReady||!activeBranch||branchLoading||detail?.branch_id!==branchId||selected.length===0)return
    submitting.current=true;setLoading(true);setError('')
    try{
      const a=await cinemaService.posAvailability(branchId,detail.id)
      if(a.showtime_id!==detail.id||a.branch_id!==branchId)throw new Error('Sai phạm vi chi nhánh')
      const blocked=new Set([...a.locked_seat_ids,...a.booked_seat_ids,...a.unavailable_seat_ids])
      if(selected.some(s=>blocked.has(s.id))){
        setSelected(prev=>prev.filter(s=>!blocked.has(s.id)));fetchLockedSeats()
        throw new Error('Một hoặc nhiều ghế không còn khả dụng. Vui lòng chọn lại.')
      }
      const response=await boxOfficeService.createBoxOfficeBooking({branch_id:branchId,showtime_id:detail.id,seat_ids:selected.map(s=>s.id)})
      if(response.code!==200||response.data?.branch_id!==branchId)throw new Error('Không xác nhận được đơn đúng chi nhánh. Kiểm tra lịch sử trước khi thử lại.')
      navigate('/admin/box-office/payment/'+encodeURIComponent(response.data.id),{
        state:{boxOfficeSale:{booking:response.data,showtime:detail,room:detail.room,seats:selected}}
      })
    }catch(err){setError(message(err,'Bán vé không thành công.'));fetchLockedSeats()}
    finally{submitting.current=false;setLoading(false)}
  }

  if(result){
    const b=result.booking
    return <AdminLayout><div className="max-w-4xl mx-auto bg-white rounded-2xl shadow p-8 text-center">
      <FaCheckCircle className="mx-auto text-6xl text-green-600 mb-4"/>
      <h1 className="text-3xl font-bold text-gray-900 mb-6">Bán vé thành công!</h1>
      <div className="text-left bg-blue-50 rounded-xl p-5 space-y-2">
        <p><b>Rạp:</b> {b.branch_code} – {b.branch_name}</p>
        <p><b>Mã đặt vé:</b> {b.id}</p><p><b>Phim:</b> {result.showtime?.movie?.title}</p>
        <p><b>Suất chiếu:</b> {formatDateTime(result.showtime?.start_time)}</p>
        <p><b>Phòng:</b> {result.room?.room_number}</p>
        <p><b>Ghế:</b> {(result.seats||[]).map(s=>s.row_number+s.seat_number).join(', ')}</p>
        <p className="text-xl text-green-700"><b>Tổng tiền:</b> {formatCurrency(b.total_amount)}</p>
      </div>
      <ConcessionReceipt bookingId={b.id} light/>
      <div className="flex justify-center gap-3 mt-6">
        <button className="bg-green-600 text-white px-5 py-3 rounded-lg flex gap-2 items-center" onClick={()=>navigate('/admin/ticket-search?bookingId='+encodeURIComponent(b.id)+'&branch_id='+encodeURIComponent(b.branch_id))}><FaTicketAlt/> {currentStaff().permissions.includes('ticket_issue')?'Xuất / In vé':'Tra cứu vé'}</button>
        <button className="bg-blue-600 text-white px-5 py-3 rounded-lg" onClick={()=>{changeBranch(b.branch_id);setRefreshBranches(n=>n+1);navigate('/admin/box-office',{replace:true,state:null})}}>Bán vé mới</button>
      </div>
    </div></AdminLayout>
  }

  return <AdminLayout><div className="space-y-6">
    <div className="bg-gradient-to-r from-blue-600 to-blue-700 text-white rounded-xl shadow p-6">
      <h1 className="text-3xl font-bold mb-2">Bán vé tại quầy</h1>
      <p>Chọn chi nhánh, suất chiếu và ghế cho khách hàng.</p>
    </div>
    <div className="bg-white rounded-xl shadow p-5">
      <label htmlFor="pos-branch" className="block font-bold mb-2">Chi nhánh làm việc</label>
      <div className="flex flex-wrap gap-3">
        {currentStaff().role==='ticket_staff'?<strong className="block p-2">{activeBranch?.code} – {activeBranch?.name}</strong>:<select id="pos-branch" value={branchId} disabled={branchLoading||loading} onChange={e=>changeBranch(e.target.value)} className="border rounded-lg p-3 min-w-[260px]">
          <option value="">Chọn chi nhánh</option>
          {branches.map(b=><option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}
        </select>}
        <button disabled={branchLoading||loading} onClick={()=>{changeBranch('');setRefreshBranches(n=>n+1)}} className="border rounded-lg px-4 py-3 disabled:opacity-50">Làm mới phân công</button>
      </div>
      {branchLoading?<p className="mt-2 text-gray-500">Đang kiểm tra quyền chi nhánh…</p>:branchError?<p role="alert" className="mt-2 text-red-700">{branchError}</p>:branches.length===0?<p className="mt-2 text-amber-700">Không có chi nhánh đang mở bán được phân công.</p>:activeBranch?<p className="mt-2 text-blue-700">{activeBranch.address||activeBranch.name}</p>:<p className="mt-2 text-gray-500">Chọn rạp trước khi bán vé.</p>}
    </div>
    {error&&<p role="alert" className="bg-red-50 text-red-700 border border-red-200 rounded-lg p-4">{error}</p>}
    {activeBranch&&!branchLoading&&!detail&&<div className="bg-white rounded-xl shadow p-6">
      <h2 className="text-xl font-bold mb-4">Suất chiếu sắp tới – {activeBranch.code}</h2>
      {loading?<p className="text-gray-500">Đang tải lịch chiếu…</p>:!schedule?.showtimes.length?<p className="text-gray-500">Không có suất chiếu khả dụng.</p>:<div className="grid gap-4">
        {schedule.showtimes.map(st=><button key={st.id} onClick={()=>openShowtime(st)} disabled={loading} className="text-left flex gap-4 border rounded-xl p-4 hover:border-blue-500 disabled:opacity-50">
          {st.poster_url?<img src={st.poster_url} alt={st.movie_title} className="w-20 h-28 object-cover rounded"/>:<FaFilm className="text-4xl text-gray-400"/>}
          <div><h3 className="text-lg font-bold">{st.movie_title}</h3><p>{formatDateTime(st.start_time)}</p><p>Phòng {st.room_number} · {st.format} · {formatCurrency(st.base_price)}</p></div>
        </button>)}
      </div>}
      {schedule&&<div className="flex items-center justify-center gap-3 mt-4">
        <button className="border rounded px-3 py-2 disabled:opacity-50" disabled={loading||page<=1} onClick={()=>setPage(p=>p-1)}>Trước</button>
        <span>Trang {page} / {Math.max(1,Math.ceil(schedule.total/schedule.size))} · {schedule.total} suất</span>
        <button className="border rounded px-3 py-2 disabled:opacity-50" disabled={loading||page*schedule.size>=schedule.total} onClick={()=>setPage(p=>p+1)}>Sau</button>
        <button className="border rounded px-3 py-2" disabled={loading} onClick={()=>setRefreshSchedule(n=>n+1)}>Làm mới</button>
      </div>}
    </div>}
    {detail&&activeBranch&&!branchLoading&&detail.branch_id===branchId&&<div className="bg-white rounded-xl shadow p-6">
      <button className="flex items-center gap-2 text-blue-700 mb-4" disabled={loading} onClick={backToSchedule}><FaArrowLeft/> Quay lại lịch chiếu</button>
      <h2 className="text-2xl font-bold mb-2">{detail.movie?.title}</h2>
      <p className="text-gray-600 mb-4">{detail.branch_code} – {detail.branch_name} · Phòng {detail.room?.room_number} · {formatDateTime(detail.start_time)}</p>
      {!availabilityReady&&<p role="alert" className="text-amber-700 mb-3">{availabilityError||'Đang kiểm tra ghế…'} <button className="underline" onClick={fetchLockedSeats}>Thử lại</button></p>}
      <SeatGrid seats={detail.seats} selectedSeats={selected} lockedSeats={lockedSeats} bookedSeats={bookedSeats} onSeatClick={selectSeat} colorScheme="client" interactive={availabilityReady&&!loading} showScreen showEntrance showLegend/>
      <div className="border-t pt-5 flex flex-wrap justify-between items-center gap-4">
        <div><p>Ghế: {selected.map(s=>s.row_number+s.seat_number).join(', ')||'Chưa chọn'}</p><p className="font-bold text-xl text-green-700">{formatCurrency(calculateBookingTotal(selected,detail.base_price))}</p></div>
        <button onClick={confirmBooking} disabled={loading||!availabilityReady||selected.length===0} className="bg-blue-600 text-white px-6 py-3 rounded-lg disabled:opacity-50">{loading?'Đang xử lý…':'Tiếp tục thanh toán'}</button>
      </div>
    </div>}
  </div></AdminLayout>
}
