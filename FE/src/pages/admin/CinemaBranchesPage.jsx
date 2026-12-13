import {Link} from 'react-router-dom'
import {useEffect,useState} from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import SeatGrid from '../../components/SeatGrid'
import {ROOM_TEMPLATES,buildSeatPreview} from '../../constants/roomTemplates'
import {cinemaService} from '../../services/cinemaService'
import {errorText} from '../../services/concessionService'

const blank={code:'',name:'',city:'Hà Nội',address:'',phone:'',image_url:''}
const planDefault={room_number:'',room_type:'STANDARD',capacity:150}
const roles={manager_staff:'Quản lý rạp',ticket_staff:'Nhân viên bán vé'}
const fields=[['code','Mã chi nhánh',20],['name','Tên chi nhánh',150],['city','Thành phố',100],['address','Địa chỉ',500],['phone','Hotline',40],['image_url','URL ảnh HTTPS',2000]]
const control='w-full border rounded-lg p-2 text-gray-900'
const button='px-4 py-2 rounded-lg bg-blue-600 text-white disabled:bg-gray-300'

export default function CinemaBranchesPage(){
 const [branches,setBranches]=useState([]),[selected,setSelected]=useState('')
 const [detail,setDetail]=useState(null),[form,setForm]=useState(blank),[plan,setPlan]=useState(planDefault)
 const [loading,setLoading]=useState(true),[busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState('')
 const [refresh,setRefresh]=useState(0)
 useEffect(()=>{
  let live=true
  cinemaService.list().then(rows=>{if(live){setBranches(rows);setSelected(prev=>prev||rows[0]?.id||'')}}).catch(e=>{if(live)setError(errorText(e))}).finally(()=>{if(live)setLoading(false)})
  return()=>{live=false}
 },[])
 useEffect(()=>{
  if(!selected){setDetail(null);return}
  let live=true
  setDetail(null);setLoading(true)
  cinemaService.detail(selected).then(data=>{
   if(live){setDetail(data);setForm(Object.fromEntries(fields.map(([key])=>[key,data.branch[key]||''])))}
  }).catch(e=>{if(live)setError(errorText(e))}).finally(()=>{if(live)setLoading(false)})
  return()=>{live=false}
 },[selected,refresh])
 const choose=id=>{setError('');setNotice('');setPlan(planDefault);setForm(blank);setSelected(id)}
 const mutate=async(action,message)=>{
  setBusy(true);setError('');setNotice('')
  try{await action();setNotice(message);setRefresh(n=>n+1);return true}
  catch(e){setError(errorText(e));return false}
  finally{setBusy(false)}
 }
 const save=async e=>{
  e.preventDefault()
  if(!form.name.trim()||(!selected&&!/^[A-Z0-9_-]{3,20}$/.test(form.code.trim().toUpperCase()))){setError('Nhập tên và mã chi nhánh hợp lệ');return}
  await mutate(async()=>{
   const result=selected?await cinemaService.update(selected,form):await cinemaService.create(form)
   setBranches(await cinemaService.list());setSelected(result.id)
  },selected?'Đã cập nhật thông tin.':'Đã tạo chi nhánh ở trạng thái chuẩn bị.')
 }
 const preview=buildSeatPreview(plan.room_type,plan.capacity)
 const draft=detail?.branch.status==='DRAFT'
 const savePlan=async e=>{
  e.preventDefault()
  if(!preview.length||!Number.isInteger(Number(plan.room_number))||Number(plan.room_number)<1||Number(plan.room_number)>9999){setError('Số phòng hoặc sức chứa không hợp lệ');return}
  const data={...plan,room_number:Number(plan.room_number),capacity:Number(plan.capacity)}
  if(detail.room_plans.some(p=>p.room_number===data.room_number)&&!window.confirm('Cập nhật cấu hình dự kiến của phòng '+data.room_number+'?'))return
  const saved=await mutate(()=>cinemaService.savePlan(selected,data),'Đã lưu phòng dự kiến; chưa tạo ghế thực tế.')
  if(saved)setPlan(planDefault)
 }
 return <AdminLayout><div className="space-y-5 text-gray-900">
  <header className="bg-white border rounded-xl p-5"><h1 className="text-2xl font-bold">Quản lý chi nhánh</h1><p className="text-gray-600 mt-1">Thiết lập thông tin, kế hoạch phòng và nhân sự của chuỗi HQ Cinema.</p></header>
  <p className="bg-amber-50 border border-amber-200 text-amber-900 rounded-xl p-4"><b>Giai đoạn thiết lập:</b> HQ001 là rạp duy nhất đang mở bán. Các rạp mới có không gian thiết lập phòng, ghế và lịch nháp riêng, chưa mở bán. Phân công cấp phạm vi truy cập không gian chi nhánh theo quyền RBAC hiện có.</p>
  {error&&<p role="alert" className="bg-red-50 text-red-700 p-3 rounded">{error}</p>}
  {notice&&<p role="status" className="bg-green-50 text-green-800 p-3 rounded">{notice}</p>}
  <section className="grid md:grid-cols-2 xl:grid-cols-4 gap-3">{branches.map(b=><button type="button" key={b.id} disabled={busy} onClick={()=>choose(b.id)} className={'bg-white border-2 rounded-xl p-4 text-left '+(selected===b.id?'border-blue-600':'border-gray-200')}><p className="text-xs text-gray-500">{b.code}</p><b>{b.name}</b><p className={b.status==='ACTIVE'?'text-green-700':'text-amber-700'}>{b.status==='ACTIVE'?'Đang hoạt động':'Đang chuẩn bị'}</p><p className="text-sm text-gray-600">{b.city||'Chưa cập nhật thành phố'}</p></button>)}</section>
  <button type="button" className={button} disabled={busy||loading} onClick={()=>choose('')}>+ Thêm chi nhánh</button>
  {loading&&<p>Đang tải dữ liệu chi nhánh…</p>}
  {(!selected||detail)&&<form onSubmit={save} className="bg-white border rounded-xl p-5 space-y-3"><h2 className="font-bold text-lg">{selected?'Thông tin '+detail.branch.code:'Thêm chi nhánh mới'}</h2><div className="grid md:grid-cols-2 gap-3">{fields.map(([key,label,max])=><label key={key} className="text-sm">{label}<input className={control} value={form[key]} maxLength={max} disabled={busy||(key==='code'&&!!selected)} required={key==='code'||key==='name'} onChange={e=>setForm(prev=>({...prev,[key]:key==='code'?e.target.value.toUpperCase():e.target.value}))}/></label>)}</div><button className={button} disabled={busy||loading}>{selected?'Lưu thông tin':'Tạo chi nhánh dự kiến'}</button></form>}
  {detail&&<Link className="inline-block rounded-lg bg-indigo-600 px-4 py-2 text-white" to={'/admin/branch-workspace/'+selected}>Mở không gian chi nhánh {detail.branch.code}</Link>}
  {detail&&<section className="bg-white border rounded-xl p-5 space-y-3">
   <h2 className="font-bold text-lg">{draft?'Kế hoạch phòng chiếu':'Phòng chiếu hiện hữu'}</h2>
   {!draft?<><p>{detail.rooms.length} phòng thực tế · {detail.rooms.reduce((sum,r)=>sum+r.actual_seats,0)} vị trí ghế thực tế</p><div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr><th>Phòng</th><th>Loại</th><th>Ghế thực tế / sức chứa</th><th>Trạng thái</th></tr></thead><tbody>{detail.rooms.map(r=><tr key={r.id} className="border-t"><td className="py-2">{r.room_number}</td><td>{r.room_type}</td><td>{r.actual_seats} / {r.capacity}</td><td>{r.status==='ACTIVE'?'Hoạt động':r.status==='MAINTENANCE'?'Bảo trì':'Ngừng hoạt động'}</td></tr>)}</tbody></table></div></>:<>
    <p className="font-medium">{detail.rooms.length} phòng đã khởi tạo · {detail.rooms.reduce((sum,r)=>sum+r.actual_seats,0)} ghế đã lưu trong không gian thiết lập.</p>
    <p>{detail.room_plans.length} phòng dự kiến · {detail.room_plans.reduce((sum,r)=>sum+r.capacity,0)} vị trí dự kiến. Mở không gian chi nhánh để khởi tạo phòng và từng ghế; chưa đưa vào hệ thống bán vé.</p>
    <div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr><th>Phòng</th><th>Loại</th><th>Sức chứa</th><th>Thao tác</th></tr></thead><tbody>{detail.room_plans.map(p=><tr key={p.room_number} className="border-t"><td className="py-2">{p.room_number}</td><td>{p.room_type}</td><td>{p.capacity}</td><td><button type="button" disabled={busy} className="text-blue-700 mr-3 underline" onClick={()=>setPlan(p)}>Sửa</button><button type="button" disabled={busy} className="text-red-700 underline" onClick={()=>{if(window.confirm('Xóa phòng dự kiến này?'))mutate(()=>cinemaService.removePlan(selected,p.room_number),'Đã xóa phòng dự kiến.')}}>Xóa</button></td></tr>)}</tbody></table></div>
    <form onSubmit={savePlan} className="border rounded-lg p-3 space-y-3"><div className="grid sm:grid-cols-3 gap-3"><label>Số phòng<input className={control} type="number" min="1" max="9999" required value={plan.room_number} onChange={e=>setPlan(p=>({...p,room_number:e.target.value}))}/></label><label>Loại phòng<select className={control} value={plan.room_type} onChange={e=>{const t=ROOM_TEMPLATES.find(t=>t.value===e.target.value);setPlan(p=>({...p,room_type:t.value,capacity:t.capacity}))}}>{ROOM_TEMPLATES.map(t=><option key={t.value} value={t.value}>{t.label}</option>)}</select></label><label>Sức chứa<input className={control} type="number" min="1" max="500" required value={plan.capacity} onChange={e=>setPlan(p=>({...p,capacity:e.target.value}))}/></label></div>
    {preview.length>0&&<details><summary className="cursor-pointer text-blue-700">Xem trước {preview.length} ghế dự kiến</summary><SeatGrid seats={preview} interactive={false} colorScheme="admin"/></details>}
    <button className={button} disabled={busy||!preview.length}>Lưu phòng dự kiến</button></form>
   </>}
  </section>}
  {detail&&<section className="bg-white border rounded-xl p-5"><h2 className="font-bold text-lg mb-3">{draft?'Phân công nhân viên thiết lập':'Nhân viên hệ thống hiện tại'}</h2><p className="text-sm text-gray-600 mb-3">{draft?'Chọn nhân viên đang hoạt động. Phân công có hiệu lực trong không gian thiết lập kết hợp quyền seat_manage hoặc showtime_manage; chưa thay đổi quyền bán hàng HQ001.':'Phân công HQ001 cho các nghiệp vụ đã kiểm tra phạm vi chi nhánh (voucher, bỏng nước, in phiếu). Các nghiệp vụ cũ còn dùng RBAC hiện hữu.'}</p>
   <div className="divide-y">{detail.staff.map(u=><label className="flex items-center gap-3 py-2" key={u.id}><input type="checkbox" checked={u.assigned} disabled={busy||(!u.assigned&&String(u.status).toUpperCase()!=='ACTIVE')} onChange={e=>mutate(()=>cinemaService.assign(selected,u.id,e.target.checked),'Đã lưu phân công chi nhánh.')}/><span>{u.name} · {roles[u.role]||u.role}{String(u.status).toUpperCase()!=='ACTIVE'?' (Không hoạt động)':''}</span></label>)}{!detail.staff.length&&<p>Chưa có tài khoản nhân viên.</p>}</div></section>}
 </div></AdminLayout>
}
