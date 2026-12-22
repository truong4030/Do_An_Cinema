import { useEffect,useRef,useState } from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import { voucherService, voucherLabel, voucherScopeLabel, errorText } from '../../services/voucherService'
const defaults={branch_scope:'ALL',branch_ids:[],code:'',name:'',description:'',discount_type:'PERCENTAGE',discount_value:20,max_discount:50000,min_order_amount:0,min_ticket_quantity:1,total_quantity:100,target_type:'ALL',start_at:'',end_at:'',status:'DRAFT'}
function localInputDate(date){
 const pad=n=>String(n).padStart(2,'0')
 return `${date.getFullYear()}-${pad(date.getMonth()+1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}
function initialForm(){
 const start=new Date(),end=new Date(start)
 end.setDate(end.getDate()+1)
 return {...defaults,start_at:localInputDate(start),end_at:localInputDate(end)}
}
function validateForm(form){
 if(form.branch_scope==='SELECTED'&&!form.branch_ids.length)return 'Chọn ít nhất một chi nhánh.'
 const code=form.code.trim().toUpperCase()
 if(!/^[A-Z0-9_-]{3,32}$/.test(code))return 'Mã voucher phải có 3–32 ký tự A–Z, 0–9, dấu gạch ngang hoặc gạch dưới.'
 if(!form.name.trim()||new TextEncoder().encode(form.name.trim()).length>150)return 'Tên chương trình không được để trống hoặc dài quá 150 byte.'
 if(new TextEncoder().encode(form.description).length>1000)return 'Mô tả không được dài quá 1000 byte.'
 if(!form.start_at||!form.end_at)return 'Vui lòng nhập thời gian bắt đầu và kết thúc.'
 const start=new Date(form.start_at),end=new Date(form.end_at)
 if(!Number.isFinite(start.getTime())||!Number.isFinite(end.getTime()))return 'Thời gian không hợp lệ.'
 if(end<=start)return 'Thời gian kết thúc phải sau thời gian bắt đầu.'
 if(!Number.isInteger(form.discount_value)||form.discount_value<1||form.discount_value>(form.discount_type==='PERCENTAGE'?100:100000000))return form.discount_type==='PERCENTAGE'?'Phần trăm giảm phải từ 1 đến 100.':'Giá trị giảm phải từ 1 đến 100.000.000.'
 if(!Number.isSafeInteger(form.max_discount)||form.max_discount<0||!Number.isSafeInteger(form.min_order_amount)||form.min_order_amount<0)return 'Giảm tối đa và đơn tối thiểu phải là số nguyên không âm.'
 if(!Number.isInteger(form.min_ticket_quantity)||form.min_ticket_quantity<1||form.min_ticket_quantity>10)return 'Số vé tối thiểu phải từ 1 đến 10.'
 if(!Number.isInteger(form.total_quantity)||form.total_quantity<1||form.total_quantity>1000000)return 'Số lượng phát hành phải từ 1 đến 1.000.000.'
 return ''
}
const numericFields=[['discount_value','Giá trị giảm'],['max_discount','Giảm tối đa (0 = không giới hạn)'],['min_order_amount','Đơn tối thiểu'],['min_ticket_quantity','Số vé tối thiểu'],['total_quantity','Số lượng phát hành']]
export default function VoucherManagementPage(){
 const [list,setList]=useState([]),[form,setForm]=useState(defaults),[error,setError]=useState(''),[busy,setBusy]=useState(false),[open,setOpen]=useState(false)
 const statusBusy=useRef(new Set())
 const [scope,setScope]=useState(null)
 useEffect(()=>{let live=true;voucherService.branches().then(d=>{if(live)setScope(d)}).catch(e=>{if(live)setError(errorText(e))});return()=>{live=false}},[])
 async function load(){try{setList(await voucherService.adminList())}catch(e){setError(errorText(e))}}
 useEffect(()=>{load()},[])
 const field=(key,value)=>setForm(f=>({...f,[key]:value}))
 async function create(e){
  e.preventDefault()
  if(busy)return
  const validation=validateForm(form)
  if(validation){setError(validation);return}
  setBusy(true);setError('')
  try{
   await voucherService.create({...form,code:form.code.trim().toUpperCase(),name:form.name.trim(),start_at:new Date(form.start_at).toISOString(),end_at:new Date(form.end_at).toISOString()})
   setOpen(false);setForm(defaults);await load()
  }catch(e){setError(errorText(e))}finally{setBusy(false)}
 }
  async function status(v,nextStatus){
  if(statusBusy.current.has(v.id)) return
  statusBusy.current.add(v.id)
  setBusy(v.id);setError('')
  try{await voucherService.status(v.id,nextStatus);await load()}
  catch(e){setError(errorText(e))}
  finally{statusBusy.current.delete(v.id);setBusy('')}
 }
 const input='w-full mt-1 border border-gray-300 rounded-lg p-2 text-gray-900'
 return <AdminLayout><div className="p-6"><div className="flex flex-wrap items-center justify-between mb-6 gap-3"><div><h1 className="text-2xl font-bold">Quản lý khuyến mãi</h1><p className="text-gray-500">Phát hành và theo dõi voucher</p></div><button onClick={()=>{setError('');if(!open)setForm({...initialForm(),branch_scope:scope?.allow_all?'ALL':'SELECTED'});setOpen(!open)}} disabled={!scope} className="bg-red-600 text-white rounded-lg px-4 py-2 disabled:opacity-50">{open?'Đóng':'＋ Tạo voucher'}</button></div>
 {error&&<p className="bg-red-100 text-red-700 p-3 rounded mb-4" role="alert">{error}</p>}
 {open&&<form onSubmit={create} className="bg-white border rounded-xl p-5 mb-6 grid md:grid-cols-2 gap-4">
 { [['code','Mã voucher'],['name','Tên chương trình'],['description','Mô tả']].map(([key,label])=><label key={key}>{label}<input className={input} required={key!=='description'} value={form[key]} onChange={e=>field(key,key==='code'?e.target.value.toUpperCase():e.target.value)}/></label>)}
 <label>Loại giảm giá<select className={input} value={form.discount_type} onChange={e=>field('discount_type',e.target.value)}><option value="PERCENTAGE">Phần trăm</option><option value="FIXED">Số tiền cố định</option></select></label>
 {numericFields.map(([key,label])=><label key={key}>{label}<input className={input} type="number" min={key==='discount_value'||key==='min_ticket_quantity'||key==='total_quantity'?1:0} max={key==='discount_value'?(form.discount_type==='PERCENTAGE'?100:100000000):key==='min_ticket_quantity'?10:key==='total_quantity'?1000000:undefined} step={1} required value={form[key]} onChange={e=>field(key,Number(e.target.value))}/></label>)}
 <fieldset className="md:col-span-2 border rounded-lg p-3"><legend className="font-semibold px-1">Phạm vi áp dụng</legend>
 <select className={input} value={form.branch_scope} onChange={e=>setForm(f=>({...f,branch_scope:e.target.value,branch_ids:[]}))}>{scope?.allow_all&&<option value="ALL">Toàn hệ thống</option>}<option value="SELECTED">Chi nhánh được chọn</option></select>
 {form.branch_scope==='SELECTED'&&<div className="grid sm:grid-cols-2 gap-2 mt-3">{(scope?.branches||[]).map(b=><label key={b.id} className="flex gap-2 items-start"><input type="checkbox" checked={form.branch_ids.includes(b.id)} onChange={e=>setForm(f=>({...f,branch_ids:e.target.checked?[...f.branch_ids,b.id]:f.branch_ids.filter(id=>id!==b.id)}))}/><span>{b.code} – {b.name}{b.status!=='ACTIVE'?' (Chưa mở bán)':''}</span></label>)}{!scope?.branches?.length&&<p>Chưa được phân công chi nhánh.</p>}</div>}
 <p className="text-sm text-gray-500 mt-2">Không đổi phạm vi sau khi phát hành. Mã chỉ dành cho rạp chưa mở bán sẽ chưa xuất hiện công khai.</p></fieldset>
 <label>Đối tượng<select className={input} value={form.target_type} onChange={e=>field('target_type',e.target.value)}><option value="ALL">Tất cả</option><option value="NEW_CUSTOMER">Đơn đầu tiên</option></select></label>
 { [['start_at','Bắt đầu'],['end_at','Kết thúc']].map(([key,label])=><label key={key}>{label}<input className={input} required type="datetime-local" min={key==='end_at'?form.start_at||undefined:undefined} value={form[key]} onChange={e=>field(key,e.target.value)}/></label>)}
 <p className="text-sm text-gray-500 md:col-span-2">Thời gian theo múi giờ thiết bị. Kết thúc phải sau bắt đầu. Voucher chỉ giảm tiền vé, không giảm tiền bỏng nước.</p>
 <button disabled={busy} className="bg-red-600 text-white rounded-lg p-2 md:col-span-2">{busy===true?'Đang lưu...':'Tạo bản nháp'}</button>
 </form>}
 <div className="overflow-x-auto bg-white border rounded-xl"><table className="w-full text-sm text-left"><thead className="bg-gray-100"><tr>{['Mã','Tên','Phạm vi','Giảm','Đã nhận','Đã dùng','Hạn sử dụng','Trạng thái','Thao tác'].map(t=><th key={t} className="p-3 whitespace-nowrap">{t}</th>)}</tr></thead><tbody>{list.map(v=><tr key={v.id} className="border-t"><td className="p-3 font-bold">{v.code}</td><td className="p-3">{v.name}</td><td className="p-3">{voucherScopeLabel(v)}</td><td className="p-3">{voucherLabel(v)}</td><td className="p-3">{v.claimed_quantity}/{v.total_quantity}</td><td className="p-3">{v.used_quantity}</td><td className="p-3">{new Date(v.end_at).toLocaleString('vi-VN')}</td><td className="p-3">{v.status}</td><td className="p-3"><button disabled={busy===v.id} onClick={()=>status(v,v.status==='ACTIVE'?'INACTIVE':'ACTIVE')} className="text-red-600 font-semibold disabled:text-gray-400">{v.status==='ACTIVE'?'Tạm dừng':'Kích hoạt'}</button></td></tr>)}</tbody></table>{list.length===0&&<tr><td colSpan={9} className="p-5 text-gray-500">Chưa có voucher.</td></tr>}</div>
 </div></AdminLayout>
}
