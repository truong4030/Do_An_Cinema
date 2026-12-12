import { useEffect,useRef,useState } from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import { voucherService, voucherLabel, errorText } from '../../services/voucherService'
const defaults={code:'',name:'',description:'',discount_type:'PERCENTAGE',discount_value:20,max_discount:50000,min_order_amount:0,min_ticket_quantity:1,total_quantity:100,target_type:'ALL',start_at:'',end_at:'',status:'DRAFT'}
const numericFields=[['discount_value','Giá trị giảm'],['max_discount','Giảm tối đa (0 = không giới hạn)'],['min_order_amount','Đơn tối thiểu'],['min_ticket_quantity','Số vé tối thiểu'],['total_quantity','Số lượng phát hành']]
export default function VoucherManagementPage(){
 const [list,setList]=useState([]),[form,setForm]=useState(defaults),[error,setError]=useState(''),[busy,setBusy]=useState(false),[open,setOpen]=useState(false)
 const statusBusy=useRef(new Set())
 async function load(){try{setList(await voucherService.adminList())}catch(e){setError(errorText(e))}}
 useEffect(()=>{load()},[])
 const field=(key,value)=>setForm(f=>({...f,[key]:value}))
 async function create(e){e.preventDefault();setBusy(true);setError('');try{await voucherService.create({...form,start_at:new Date(form.start_at).toISOString(),end_at:new Date(form.end_at).toISOString()});setOpen(false);setForm(defaults);await load()}catch(e){setError(errorText(e))}finally{setBusy(false)}}
  async function status(v,nextStatus){
  if(statusBusy.current.has(v.id)) return
  statusBusy.current.add(v.id)
  setBusy(v.id);setError('')
  try{await voucherService.status(v.id,nextStatus);await load()}
  catch(e){setError(errorText(e))}
  finally{statusBusy.current.delete(v.id);setBusy('')}
 }
 const input='w-full mt-1 border border-gray-300 rounded-lg p-2 text-gray-900'
 return <AdminLayout><div className="p-6"><div className="flex flex-wrap items-center justify-between mb-6 gap-3"><div><h1 className="text-2xl font-bold">Quản lý khuyến mãi</h1><p className="text-gray-500">Phát hành và theo dõi voucher</p></div><button onClick={()=>setOpen(!open)} className="bg-red-600 text-white rounded-lg px-4 py-2">{open?'Đóng':'＋ Tạo voucher'}</button></div>
 {error&&<p className="bg-red-100 text-red-700 p-3 rounded mb-4" role="alert">{error}</p>}
 {open&&<form onSubmit={create} className="bg-white border rounded-xl p-5 mb-6 grid md:grid-cols-2 gap-4">
 { [['code','Mã voucher'],['name','Tên chương trình'],['description','Mô tả']].map(([key,label])=><label key={key}>{label}<input className={input} required={key!=='description'} value={form[key]} onChange={e=>field(key,e.target.value)}/></label>)}
 <label>Loại giảm giá<select className={input} value={form.discount_type} onChange={e=>field('discount_type',e.target.value)}><option value="PERCENTAGE">Phần trăm</option><option value="FIXED">Số tiền cố định</option></select></label>
 {numericFields.map(([key,label])=><label key={key}>{label}<input className={input} type="number" min={key==='discount_value'||key==='min_ticket_quantity'||key==='total_quantity'?1:0} required value={form[key]} onChange={e=>field(key,Number(e.target.value))}/></label>)}
 <label>Đối tượng<select className={input} value={form.target_type} onChange={e=>field('target_type',e.target.value)}><option value="ALL">Tất cả</option><option value="NEW_CUSTOMER">Đơn đầu tiên</option></select></label>
 { [['start_at','Bắt đầu'],['end_at','Kết thúc']].map(([key,label])=><label key={key}>{label}<input className={input} required type="datetime-local" value={form[key]} onChange={e=>field(key,e.target.value)}/></label>)}
 <button disabled={busy} className="bg-red-600 text-white rounded-lg p-2 md:col-span-2">Tạo bản nháp</button>
 </form>}
 <div className="overflow-x-auto bg-white border rounded-xl"><table className="w-full text-sm text-left"><thead className="bg-gray-100"><tr>{['Mã','Tên','Giảm','Đã nhận','Đã dùng','Hạn sử dụng','Trạng thái','Thao tác'].map(t=><th key={t} className="p-3 whitespace-nowrap">{t}</th>)}</tr></thead><tbody>{list.map(v=><tr key={v.id} className="border-t"><td className="p-3 font-bold">{v.code}</td><td className="p-3">{v.name}</td><td className="p-3">{voucherLabel(v)}</td><td className="p-3">{v.claimed_quantity}/{v.total_quantity}</td><td className="p-3">{v.used_quantity}</td><td className="p-3">{new Date(v.end_at).toLocaleString('vi-VN')}</td><td className="p-3">{v.status}</td><td className="p-3"><button disabled={busy===v.id} onClick={()=>status(v,v.status==='ACTIVE'?'INACTIVE':'ACTIVE')} className="text-red-600 font-semibold disabled:text-gray-400">{v.status==='ACTIVE'?'Tạm dừng':'Kích hoạt'}</button></td></tr>)}</tbody></table>{list.length===0&&<tr><td colSpan={8} className="p-5 text-gray-500">Chưa có voucher.</td></tr>}</div>
 </div></AdminLayout>
}
