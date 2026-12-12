import {useEffect,useState} from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import {concessionService,money,errorText} from '../../services/concessionService'
const labels={RESERVED:'Chờ thanh toán',PAID:'Đã thanh toán',PREPARING:'Đang chuẩn bị',READY:'Sẵn sàng',COLLECTED:'Đã giao',CANCELLED:'Đã hủy'}
export default function ConcessionOrdersPage(){
 const [orders,setOrders]=useState([]),[code,setCode]=useState(''),[error,setError]=useState(''),[busy,setBusy]=useState(false)
 const load=async()=>{try{setOrders(await concessionService.orders())}catch(e){setError(errorText(e))}}
 useEffect(()=>{load();const timer=setInterval(load,10000);return()=>clearInterval(timer)},[])
 const advance=async(c,status)=>{setBusy(true);setError('');try{await concessionService.fulfill(c,status);setCode('');await load()}catch(e){setError(errorText(e))}finally{setBusy(false)}}
 return <AdminLayout><main className="p-6"><h1 className="text-2xl font-bold mb-4">Giao bỏng nước</h1>{error&&<p role="alert" className="text-red-600">{error}</p>}<form className="flex gap-2 mb-5" onSubmit={e=>{e.preventDefault();advance(code.trim(),'COLLECTED')}}><input className="border rounded p-2 flex-1" required placeholder="Nhập mã nhận đồ của khách" value={code} onChange={e=>setCode(e.target.value)}/><button disabled={busy} className="bg-green-600 text-white rounded p-2">Xác nhận giao</button></form><div className="grid lg:grid-cols-2 gap-4">{orders.map(o=><article key={o.booking_id} className="bg-white border rounded-xl p-4"><p className="text-sm break-all">Booking: {o.booking_id}</p><b>{labels[o.status]}</b>{o.items.map(i=><p key={i.product_id}>{i.quantity} × {i.name}</p>)}<p className="font-bold">{money(o.total)}</p>{o.status==='PAID'&&<button disabled={busy} onClick={()=>advance(o.pickup_code,'PREPARING')} className="bg-blue-600 text-white rounded p-2 mt-2">Chuẩn bị</button>}{o.status==='PREPARING'&&<button disabled={busy} onClick={()=>advance(o.pickup_code,'READY')} className="bg-blue-600 text-white rounded p-2 mt-2">Sẵn sàng giao</button>}</article>)}</div></main></AdminLayout>
}
