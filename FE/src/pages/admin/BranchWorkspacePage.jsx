import BranchInventory from '../../components/admin/BranchInventory'
import {useEffect,useState} from 'react'
import {Link,useNavigate,useParams} from 'react-router-dom'
import AdminLayout from '../../components/admin/AdminLayout'
import SeatGrid from '../../components/SeatGrid'
import {ROOM_TEMPLATES,buildSeatPreview} from '../../constants/roomTemplates'
import {cinemaService} from '../../services/cinemaService'
import {errorText} from '../../services/concessionService'

const field='block w-full rounded-lg border border-gray-300 p-2 text-gray-900'
const action='rounded-lg bg-blue-600 px-4 py-2 text-white disabled:opacity-50'
const panel='bg-white border rounded-xl p-5 space-y-3'
const defaultRoom={room_number:'',room_type:'STANDARD',capacity:150}
const defaultSchedule={room_id:'',movie_id:'',start_time:'',format:'2D',base_price:65000}
const typeName=t=>ROOM_TEMPLATES.find(x=>x.value===t)?.label||t
const statusNames={AVAILABLE:'Có thể sử dụng',MAINTENANCE:'Bảo trì',BLOCKED:'Khóa'}
const vnTime=value=>new Date(value).toLocaleString('vi-VN',{timeZone:'Asia/Ho_Chi_Minh',hour:'2-digit',minute:'2-digit',day:'2-digit',month:'2-digit',year:'numeric'})

export default function BranchWorkspacePage(){
 const {branchId}=useParams()
 const navigate=useNavigate()
 const [branches,setBranches]=useState([]),[listLoading,setListLoading]=useState(true)
 const [detail,setDetail]=useState(null),[error,setError]=useState(''),[notice,setNotice]=useState('')
 const [activation,setActivation]=useState(null),[activationError,setActivationError]=useState(''),[confirmCode,setConfirmCode]=useState('')
 const [preparation,setPreparation]=useState(null),[preparationError,setPreparationError]=useState('')
 const [busy,setBusy]=useState(false),[loading,setLoading]=useState(false),[refresh,setRefresh]=useState(0)
 const [room,setRoom]=useState(defaultRoom),[custom,setCustom]=useState(false),[schedule,setSchedule]=useState(defaultSchedule)
 const [chosenRoom,setChosenRoom]=useState(''),[seatState,setSeatState]=useState(null),[seatID,setSeatID]=useState(''),[seatStatus,setSeatStatus]=useState('AVAILABLE')
 useEffect(()=>{
  let live=true
  cinemaService.workspaces().then(data=>{if(live)setBranches(data)}).catch(e=>{if(live)setError(errorText(e))}).finally(()=>{if(live)setListLoading(false)})
  return()=>{live=false}
 },[])
 useEffect(()=>{
  if(!branchId&&!listLoading&&branches.length)navigate('/admin/branch-workspace/'+branches[0].id,{replace:true})
 },[branchId,branches,listLoading,navigate])
 useEffect(()=>{
  if(!branchId)return
  let live=true
  setLoading(true);setError('')
  cinemaService.workspace(branchId).then(d=>{if(live)setDetail(d)}).catch(e=>{if(live){setDetail(null);setError(errorText(e))}}).finally(()=>{if(live)setLoading(false)})
  return()=>{live=false}
 },[branchId,refresh])
 useEffect(()=>{
  setRoom(defaultRoom);setCustom(false);setSchedule(defaultSchedule);setChosenRoom('');setSeatID('');setSeatState(null);setNotice('')
 },[branchId])
 useEffect(()=>{
  if(!branchId||!chosenRoom)return
  let live=true
  setSeatState(null)
  cinemaService.seats(branchId,chosenRoom).then(seats=>{if(live)setSeatState({branchId,roomId:chosenRoom,seats})}).catch(e=>{if(live)setError(errorText(e))})
  return()=>{live=false}
 },[branchId,chosenRoom,refresh])
 const data=detail?.branch.id===branchId?detail:null
 const seats=seatState?.branchId===branchId&&seatState?.roomId===chosenRoom?seatState.seats:null
 const draft=data?.branch.status==='DRAFT'
 const canReview=draft&&data.access.setup&&(data.access.manage_rooms||data.access.manage_seats||data.access.manage_showtimes)
 useEffect(()=>{
  setPreparation(null);setPreparationError('')
  if(!canReview||!branchId)return
  let live=true
  cinemaService.preparation(branchId).then(p=>{if(live)setPreparation({branchId,...p})}).catch(e=>{if(live)setPreparationError(errorText(e))})
  return()=>{live=false}
 },[branchId,refresh,canReview])
 const prep=preparation?.branchId===branchId?preparation:null
 const operational=draft&&!!data?.operational
 const canActivate=!!data?.can_activate
 useEffect(()=>{
  setActivation(null);setActivationError('');setConfirmCode('')
  if(!canActivate||!branchId)return
  let live=true
  cinemaService.activation(branchId).then(a=>{if(live)setActivation(a)}).catch(e=>{if(live)setActivationError(errorText(e))})
  return()=>{live=false}
 },[branchId,refresh,canActivate])
 const canRooms=draft&&data.access.manage_rooms&&prep&&!prep.prepared
 const canSeatEdit=data?.access.setup&&data.access.manage_seats&&((draft&&prep&&!prep.prepared)||operational)
 const canSchedules=data?.access.setup&&((draft&&data.access.manage_showtimes&&prep&&!prep.prepared)||(operational&&data.access.manage_showtimes))
 const preview=buildSeatPreview(room.room_type,room.capacity)
 const mutate=async(fn,msg)=>{
  setBusy(true);setError('');setNotice('')
  try{await fn();setRefresh(n=>n+1);setNotice(msg);return true}
  catch(e){setError(errorText(e));return false}
  finally{setBusy(false)}
 }
 const createRoom=async p=>{
  const payload={room_number:Number(p.room_number),room_type:p.room_type,capacity:Number(p.capacity)}
  if(!Number.isInteger(payload.room_number)||payload.room_number<1||payload.room_number>9999||!buildSeatPreview(payload.room_type,payload.capacity).length){setError('Số phòng hoặc sức chứa không hợp lệ');return}
  if(!window.confirm('Khởi tạo phòng '+payload.room_number+' và '+payload.capacity+' ghế tại '+data.branch.name+'?'))return
  const ok=await mutate(()=>cinemaService.createRoom(branchId,payload),'Đã lưu phòng và ghế trong không gian thiết lập.')
  if(ok)setRoom({...defaultRoom})
 }
 const createSchedule=async e=>{
  e.preventDefault()
  if(!schedule.room_id||!schedule.movie_id||!schedule.start_time||!Number.isInteger(Number(schedule.base_price))||Number(schedule.base_price)<1||Number(schedule.base_price)>10000000){setError('Vui lòng nhập đầy đủ phòng, phim, thời gian và giá vé hợp lệ');return}
  const payload={...schedule,base_price:Number(schedule.base_price),start_time:schedule.start_time+':00+07:00'}
  const ok=await mutate(()=>operational?cinemaService.createOperationalShowtime(branchId,payload):cinemaService.createShowtime(branchId,payload),draft?'Đã lưu lịch; chưa mở bán vé.':'Đã tạo suất chiếu vận hành.')
  if(ok)setSchedule(defaultSchedule)
 }
 const chooseScheduleRoom=id=>{
  const r=data.rooms.find(x=>x.id===id)
  setSchedule(p=>({...p,room_id:id,format:r?.room_type==='IMAX'?'IMAX':'2D'}))
 }
 return <AdminLayout><div className="space-y-5 text-gray-900">
  <header className={panel}><h1 className="text-2xl font-bold">Không gian chi nhánh</h1><p className="text-gray-600">Chỉ hiển thị chi nhánh bạn có quyền truy cập. Thiết lập phòng, ghế và lịch chiếu nháp theo từng rạp.</p>
   <label className="block max-w-xl">Chi nhánh<select className={field} value={branchId||''} disabled={busy||listLoading} onChange={e=>{setError('');navigate('/admin/branch-workspace/'+e.target.value)}}><option value="" disabled>Chọn chi nhánh</option>{branches.map(b=><option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}</select></label>
  </header>
  {error&&<p role="alert" className="bg-red-50 p-3 rounded text-red-700">{error}</p>}
  {notice&&<p role="status" className="bg-green-50 p-3 rounded text-green-800">{notice}</p>}
  {(listLoading||loading)&&<p>Đang tải dữ liệu chi nhánh…</p>}
  {!listLoading&&!branches.length&&<p>Không có chi nhánh được phân công hoặc bạn chưa có quyền thiết lập.</p>}
  {data&&<>
   {canReview&&<section className={panel}>
    <h2 className="font-bold text-lg">Xác nhận cấu hình chuẩn bị vận hành</h2>
    <p className="text-sm text-gray-600">Xác nhận sẽ khóa cấu hình. Sau khi đủ điều kiện, quản trị viên có thể chuyển nguyên ID phòng, ghế và lịch vào bảng vận hành. Sau chuyển đổi, cấu hình bị khóa; rạp vẫn DRAFT và chưa mở bán.</p>
    {preparationError&&<p role="alert" className="text-red-700">{preparationError}</p>}
    {!prep&&!preparationError&&<p>Đang kiểm tra điều kiện…</p>}
    {prep&&<>
     <p className="font-semibold">{prep.promoted?'Đã chuyển vào bảng vận hành – chưa mở bán':prep.prepared?'Đã xác nhận chuẩn bị – chưa mở bán':'Chưa xác nhận chuẩn bị'}</p>
     {prep.promoted_at&&<p className="text-sm">Chuyển dữ liệu lúc: {vnTime(prep.promoted_at)}</p>}
     {prep.prepared_at&&<p className="text-sm">Xác nhận lúc: {vnTime(prep.prepared_at)}</p>}
     <p>{prep.rooms} phòng · {prep.seats} ghế · {prep.future_showtimes} suất tương lai · {prep.staff} nhân viên · {prep.enabled_products} sản phẩm có hàng</p>
     {!!prep.blockers.length&&<div className="bg-red-50 p-3 rounded text-red-700"><b>Điều kiện chưa đạt</b><ul className="list-disc pl-5">{prep.blockers.map(x=><li key={x}>{x}</li>)}</ul></div>}
     {!!prep.warnings.length&&<div className="bg-amber-50 p-3 rounded text-amber-800"><b>Lưu ý trước mở bán</b><ul className="list-disc pl-5">{prep.warnings.map(x=><li key={x}>{x}</li>)}</ul></div>}
     {prep.can_manage&&!prep.promoted&&(prep.prepared?<button type="button" className={action} disabled={busy||loading} onClick={()=>{if(window.confirm('Mở lại cấu hình để chỉnh sửa?'))mutate(()=>cinemaService.reopen(branchId),'Đã mở lại cấu hình; rạp vẫn chưa mở bán.')}}>Mở lại cấu hình</button>:<button type="button" className={action} disabled={busy||loading||!prep.can_prepare} onClick={()=>{if(window.confirm('Xác nhận và khóa cấu hình? Không mở bán vé.'))mutate(()=>cinemaService.prepare(branchId),'Đã xác nhận chuẩn bị; chưa mở bán vé.')}}>Xác nhận chuẩn bị</button>)}
     {prep.can_manage&&prep.prepared&&!prep.promoted&&<button type="button" className={action+' ml-2'} disabled={busy||loading||!prep.can_promote} onClick={()=>{if(window.confirm('Chuyển nguyên ID phòng, ghế, lịch vào bảng vận hành? Rạp vẫn chưa mở bán; không thể mở lại cấu hình sau bước này.'))mutate(()=>cinemaService.promote(branchId),'Đã chuyển dữ liệu vận hành, giữ nguyên ID và khóa mở bán.')}}>Chuyển dữ liệu vận hành</button>}
     {prep.promoted&&<p className="text-sm text-amber-800">Cấu hình gốc chỉ đọc. Có thể hủy lịch quá hạn và tạo lịch vận hành mới ở bên dưới; rạp vẫn chưa mở bán.</p>}
    </>}
   </section>}
   {canActivate&&<section className={panel}>
    <h2 className="font-bold text-lg">Kiểm tra và kích hoạt chi nhánh</h2>
    <p className="text-gray-600">Kiểm tra điều kiện vận hành hiện tại. Chỉ Admin được kích hoạt; mở bán thật sau khi xác nhận.</p>
    <button className={action} disabled={busy||loading} onClick={()=>setRefresh(n=>n+1)}>Kiểm tra lại</button>
    {activationError&&<p className="text-red-700">{activationError}</p>}
    {activation?.branch_id===branchId&&<>
     {activation.blockers.length>0?<ul className="list-disc pl-5 text-red-700">{activation.blockers.map(x=><li key={x}>{x}</li>)}</ul>:<p className="text-green-700 font-semibold">Đủ điều kiện kích hoạt theo kiểm tra hệ thống.</p>}
     {activation.can_activate&&<form className="space-y-2" onSubmit={async e=>{e.preventDefault();if(confirmCode!==data.branch.code)return;if(!window.confirm('Kích hoạt '+data.branch.code+' và mở bán vé thật?'))return;await mutate(()=>cinemaService.activate(branchId,confirmCode),'Đã kích hoạt chi nhánh.')}}>
      <label>Nhập chính xác mã {data.branch.code}<input className={field} value={confirmCode} onChange={e=>setConfirmCode(e.target.value)} required/></label>
      <button className={action} disabled={busy||loading||confirmCode!==data.branch.code}>Kích hoạt chi nhánh</button>
     </form>}
    </>}
   </section>}
   {data.access.manage_inventory&&(!draft||data.access.setup)&&<BranchInventory key={branchId} branch={data.branch}/>}
   <section className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-amber-900"><b>{data.branch.code} – {data.branch.name}</b><p>{draft?(prep?.promoted?'Dữ liệu đã chuyển vào bảng vận hành, bản cấu hình gốc chỉ đọc. Chi nhánh vẫn chưa mở bán.':'Phòng và ghế có ID riêng, được lưu trong không gian chuẩn bị. Chỉ mở bán sau khi kích hoạt.'):'Chi nhánh đang mở bán. Chọn chức năng bên dưới để quản lý tại rạp này.'}</p><p className="text-sm mt-2">Quyền hiện hành: {data.access.manage_rooms?'Quản lý phòng, ghế. ':''}{data.access.manage_showtimes?'Quản lý lịch chiếu.':''}</p></section>
   {!draft&&(data.access.view_rooms||data.access.manage_showtimes)&&<div className={panel}>{data.access.view_rooms&&<><Link className="text-blue-700 underline mr-4" to={`/admin/rooms?branch_id=${branchId}`}>Phòng chiếu</Link>{data.access.manage_seats&&<Link className="text-blue-700 underline mr-4" to={`/admin/seats?branch_id=${branchId}`}>Ghế ngồi</Link>}</>}{data.access.manage_showtimes&&<Link className="text-blue-700 underline" to={`/admin/showtimes?branch_id=${branchId}`}>Lịch chiếu</Link>}</div>}
   {data.access.view_rooms&&(!draft||data.access.setup)&&<section className={panel}>
    <h2 className="font-bold text-lg">{draft?'Phòng đã khởi tạo cấu hình':'Phòng chiếu hiện hữu'}</h2>
    <p>{data.rooms.length} phòng · {data.rooms.reduce((n,r)=>n+r.actual_seats,0)} ghế đã lưu</p>
    <div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr><th>Phòng</th><th>Loại</th><th>Ghế / sức chứa</th><th>Trạng thái</th><th>Thao tác</th></tr></thead><tbody>{data.rooms.map(r=><tr key={r.id} className="border-t"><td className="py-3">{r.room_number}</td><td>{typeName(r.room_type)}</td><td>{r.actual_seats} / {r.capacity}</td><td>{draft?(prep?.promoted?'Đã chuyển – chưa mở bán':'Đã khởi tạo – chưa mở bán'):r.status==='ACTIVE'?'Hoạt động':r.status==='MAINTENANCE'?'Bảo trì':'Ngừng hoạt động'}</td><td>{draft?data.access.manage_seats&&<button type="button" className="text-blue-700 underline" disabled={busy} onClick={()=>{setChosenRoom(r.id);setSeatID('')}}>Xem ghế</button>:data.access.manage_seats&&<Link className="text-blue-700 underline" to={`/admin/seats?branch_id=${branchId}&roomId=${r.id}`}>Xem ghế</Link>}</td></tr>)}</tbody></table></div>
    {!data.rooms.length&&<p>Chưa có phòng được khởi tạo.</p>}
    {draft&&!!chosenRoom&&<div className="border rounded-xl p-3 space-y-3"><h3 className="font-semibold">Sơ đồ ghế – Phòng {data.rooms.find(r=>r.id===chosenRoom)?.room_number}</h3>{seats?<><SeatGrid seats={seats} colorScheme="admin" interactive={false}/><p className="text-sm">Đã lưu {seats.length} ghế · Khả dụng {seats.filter(s=>s.status==='AVAILABLE').length}</p>{canSeatEdit&&<form className="grid md:grid-cols-3 gap-3 items-end" onSubmit={async e=>{e.preventDefault();await mutate(()=>operational?cinemaService.operationalSeatStatus(branchId,chosenRoom,seatID,seatStatus):cinemaService.seatStatus(branchId,chosenRoom,seatID,seatStatus),'Đã cập nhật trạng thái ghế.')}}><label>Ghế<select className={field} value={seatID} required onChange={e=>{const s=seats.find(x=>x.id===e.target.value);setSeatID(e.target.value);setSeatStatus(s?.status||'AVAILABLE')}}><option value="">Chọn ghế</option>{seats.map(s=><option key={s.id} value={s.id}>{s.row_number}{s.seat_number} – {statusNames[s.status]||s.status}</option>)}</select></label><label>Trạng thái<select className={field} value={seatStatus} onChange={e=>setSeatStatus(e.target.value)}>{Object.entries(statusNames).map(([v,l])=><option key={v} value={v}>{l}</option>)}</select></label><button className={action} disabled={busy||!seatID}>Lưu trạng thái</button></form>}</>:<p>Đang tải sơ đồ ghế…</p>}</div>}
   </section>}
   {draft&&data.access.setup&&data.access.view_rooms&&<section className={panel}><h2 className="font-bold text-lg">Kế hoạch phòng chưa khởi tạo</h2>{!data.room_plans.length&&<p>Không có kế hoạch đang chờ.</p>}{data.room_plans.map(p=><div key={p.room_number} className="flex flex-wrap justify-between items-center border-b py-2 gap-2"><span>Phòng {p.room_number} · {typeName(p.room_type)} · {p.capacity} ghế</span>{canRooms&&<button type="button" disabled={busy||loading} className={action} onClick={()=>createRoom(p)}>Khởi tạo phòng và ghế</button>}</div>)}</section>}
   {canRooms&&<section className={panel}><h2 className="font-bold text-lg">Tạo phòng mới</h2><form className="space-y-3" onSubmit={e=>{e.preventDefault();createRoom(room)}}>
    <label><input type="checkbox" checked={custom} onChange={e=>{setCustom(e.target.checked);if(!e.target.checked)setRoom(p=>({...p,capacity:ROOM_TEMPLATES.find(t=>t.value===p.room_type).capacity}))}}/> Cấu hình sức chứa tùy chỉnh (1–500)</label>
    <div className="grid md:grid-cols-3 gap-3"><label>Số phòng<input className={field} type="number" min="1" max="9999" required value={room.room_number} onChange={e=>setRoom(p=>({...p,room_number:e.target.value}))}/></label><label>Loại phòng<select className={field} value={room.room_type} onChange={e=>{const t=ROOM_TEMPLATES.find(x=>x.value===e.target.value);setRoom(p=>({...p,room_type:t.value,capacity:custom?p.capacity:t.capacity}))}}>{ROOM_TEMPLATES.map(t=><option key={t.value} value={t.value}>{t.label}</option>)}</select></label><label>Sức chứa{custom?<input className={field} type="number" min="1" max="500" required value={room.capacity} onChange={e=>setRoom(p=>({...p,capacity:e.target.value}))}/>:<select className={field} value={room.capacity} onChange={e=>{const t=ROOM_TEMPLATES.find(x=>x.capacity===Number(e.target.value));setRoom(p=>({...p,capacity:t.capacity,room_type:t.value}))}}>{ROOM_TEMPLATES.map(t=><option key={t.value} value={t.capacity}>{t.capacity} ghế – {t.label}</option>)}</select>}</label></div>
    <details><summary className="cursor-pointer text-blue-700">Xem trước {preview.length} vị trí</summary><SeatGrid seats={preview} colorScheme="admin" interactive={false}/></details><button className={action} disabled={busy||loading||!preview.length}>Tạo phòng và ghế</button>
   </form></section>}
   {data.access.setup&&data.access.manage_showtimes&&(draft||operational)&&<section className={panel}><h2 className="font-bold text-lg">{operational?'Lịch chiếu vận hành':'Lịch chiếu nháp'}</h2><p className="text-sm text-gray-600">Giờ Việt Nam (UTC+7). Giờ kết thúc tính theo thời lượng phim, có 15 phút chuyển suất. Lịch của rạp DRAFT không được mở bán; lịch mới của rạp ACTIVE được mở bán.</p>
    <div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr><th>Phim</th><th>Phòng</th><th>Bắt đầu</th><th>Kết thúc</th><th>Định dạng</th><th>Giá cơ bản</th><th>Thao tác</th></tr></thead><tbody>{data.showtimes.map(st=><tr key={st.id} className="border-t"><td className="py-3">{st.movie_title}</td><td>{st.room_number}</td><td>{vnTime(st.start_time)}</td><td>{vnTime(st.end_time)}</td><td>{st.format}</td><td>{st.base_price.toLocaleString('vi-VN')} đ</td><td>{operational&&<span className="mr-2">{st.status}</span>}{canSchedules&&(!operational||['PREPARED','SCHEDULED'].includes(st.status))&&<button type="button" disabled={busy} className="text-red-700 underline" onClick={()=>{if(window.confirm(operational?'Hủy suất chiếu chưa có giao dịch?':'Xóa suất chiếu nháp này?'))mutate(()=>operational?cinemaService.cancelOperationalShowtime(branchId,st.id):cinemaService.removeShowtime(branchId,st.id),operational?'Đã hủy suất chiếu, giữ lịch sử.':'Đã xóa suất nháp.')}}>{operational?'Hủy':'Xóa'}</button>}</td></tr>)}</tbody></table></div>
    {!data.showtimes.length&&<p>Chưa có lịch chiếu nháp.</p>}
    {canSchedules&&<form onSubmit={createSchedule} className="border rounded-xl p-3 grid md:grid-cols-2 xl:grid-cols-3 gap-3 items-end">
     <label>Phòng<select className={field} required value={schedule.room_id} onChange={e=>chooseScheduleRoom(e.target.value)}><option value="">Chọn phòng đã khởi tạo</option>{data.rooms.map(r=><option key={r.id} value={r.id}>{r.room_number} – {typeName(r.room_type)}</option>)}</select></label>
     <label>Phim<select className={field} required value={schedule.movie_id} onChange={e=>setSchedule(p=>({...p,movie_id:e.target.value}))}><option value="">Chọn phim</option>{data.movies.map(m=><option key={m.id} value={m.id}>{m.title} ({m.duration} phút)</option>)}</select></label>
     <label>Ngày giờ chiếu (Việt Nam)<input className={field} type="datetime-local" step="60" required value={schedule.start_time} onChange={e=>setSchedule(p=>({...p,start_time:e.target.value}))}/></label>
     <label>Định dạng<select className={field} value={schedule.format} disabled={data.rooms.find(r=>r.id===schedule.room_id)?.room_type==='IMAX'} onChange={e=>setSchedule(p=>({...p,format:e.target.value}))}>{(data.rooms.find(r=>r.id===schedule.room_id)?.room_type==='IMAX'?['IMAX']:['2D','3D']).map(f=><option key={f}>{f}</option>)}</select></label>
     <label>Giá cơ bản (VNĐ)<input className={field} type="number" min="1" max="10000000" required value={schedule.base_price} onChange={e=>setSchedule(p=>({...p,base_price:e.target.value}))}/></label><button className={action} disabled={busy||loading||!data.rooms.length||!data.movies.length}>{operational?'Lưu lịch vận hành':'Lưu lịch nháp'}</button>
    </form>}
   </section>}
  </>}
 </div></AdminLayout>
}
