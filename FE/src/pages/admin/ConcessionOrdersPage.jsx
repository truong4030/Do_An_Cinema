import {currentStaff} from '../../services/permissionService'
import {useEffect,useRef,useState} from 'react'
import AdminLayout from '../../components/admin/AdminLayout'
import {concessionService,money,errorText} from '../../services/concessionService'
import {orderLabels} from '../../utils/printTicket'

function CameraScanner({onCode,onClose}){
 const video=useRef(null)
 const [error,setError]=useState('')
 useEffect(()=>{
  let live=true,stream,timer
  async function start(){
   try{
    if(!window.BarcodeDetector||!navigator.mediaDevices?.getUserMedia)throw new Error('Trình duyệt chưa hỗ trợ quét QR bằng camera. Hãy dùng máy quét hoặc nhập mã.')
    const formats=await window.BarcodeDetector.getSupportedFormats()
    if(!formats.includes('qr_code'))throw new Error('Camera không hỗ trợ QR. Hãy nhập mã.')
    const detector=new window.BarcodeDetector({formats:['qr_code']})
    stream=await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:'environment'}},audio:false})
    if(!live){stream.getTracks().forEach(track=>track.stop());return}
    video.current.srcObject=stream
    await video.current.play()
    const scan=async()=>{
     if(!live)return
     try{
      if(video.current?.readyState>=2){
       const codes=await detector.detect(video.current)
       const code=codes.find(item=>/^[0-9a-f-]{36}$/i.test(item.rawValue))?.rawValue
       if(code&&live){onCode(code);return}
      }
     }catch{/* Continue while camera is active. */}
     if(live)timer=window.setTimeout(scan,250)
    }
    scan()
   }catch(e){if(live)setError(e.message||'Không thể mở camera')}
  }
  start()
  return()=>{live=false;window.clearTimeout(timer);stream?.getTracks().forEach(track=>track.stop())}
  // The scanner session uses the callback from its initial render.
 },[])
 return <section className="border rounded p-3 mb-4"><video ref={video} playsInline muted className="max-h-64 mx-auto w-full"/>{error&&<p className="text-red-700">{error}</p>}<button className="border rounded px-3 py-2 mt-2" onClick={onClose}>Đóng camera</button></section>
}
const nextStatus={PAID:'PREPARING',PREPARING:'READY',READY:'COLLECTED'}
const nextLabel={PAID:'Bắt đầu chuẩn bị',PREPARING:'Đã chuẩn bị xong',READY:'Xác nhận đã giao'}
function FulfillmentWorkspace({branch,onBusy}){
 const [orders,setOrders]=useState([]),[code,setCode]=useState(''),[selected,setSelected]=useState(null)
 const [error,setError]=useState(''),[success,setSuccess]=useState(''),[busy,setBusy]=useState(false),[camera,setCamera]=useState(false)
 const pending=useRef(false),alive=useRef(true),sequence=useRef(0)
 const load=async(signal)=>{
  const seq=++sequence.current
  try{
   const rows=await concessionService.orders(branch.id,signal)
   if(alive.current&&seq===sequence.current)setOrders(rows)
  }catch(e){if(alive.current&&seq===sequence.current&&!signal?.aborted){setOrders([]);setError(errorText(e))}}
 }
 useEffect(()=>{
  alive.current=true
  const controller=new AbortController()
  load(controller.signal);const timer=setInterval(()=>{if(!pending.current)load(controller.signal)},10000)
  return()=>{alive.current=false;sequence.current++;controller.abort();clearInterval(timer)}
 },[branch.id])
 const start=()=>{if(pending.current)return false;pending.current=true;setBusy(true);onBusy(true);setError('');setSuccess('');return true}
 const finish=()=>{pending.current=false;if(alive.current){setBusy(false);onBusy(false)}}
 const lookup=async raw=>{
  if(!start())return
  setCamera(false);setSelected(null)
  try{const v=await concessionService.lookup(raw.trim(),branch.id);if(v.branch_id!==branch.id)throw new Error('Sai chi nhánh');if(alive.current){setSelected(v);setCode(raw.trim())}}catch(e){if(alive.current)setError(errorText(e))}finally{finish()}
 }
 const advance=async(c,status)=>{
  if(status==='COLLECTED'&&!window.confirm('Xác nhận đã giao đủ sản phẩm cho khách tại '+branch.code+'?'))return
  if(!start())return
  try{
   await concessionService.fulfill(c,status,branch.id)
   if(!alive.current)return
   setSuccess(status==='COLLECTED'?'Đã giao bỏng nước. Mã này không thể nhận lần nữa.':'Đã cập nhật trạng thái.')
   if(selected&&code){const v=await concessionService.lookup(code.trim(),branch.id);setSelected(v.branch_id===branch.id?v:null)}
   await load()
  }catch(e){if(alive.current){setError(errorText(e));setSelected(null);await load()}}finally{finish()}
 }
 const order=selected?.order
 const eligible=selected?.paid&&selected.booking_status==='CONFIRMED'&&order?.pickup_code
 const button='px-4 py-2 bg-blue-600 text-white rounded disabled:bg-gray-300'
 return <section className="space-y-5"><p className="font-semibold text-blue-700">{branch.code} – {branch.name}</p>
 {error&&<p role="alert" className="bg-red-50 text-red-700 p-3 rounded">{error}</p>}
 {success&&<p className="bg-green-50 text-green-700 p-3 rounded">{success}</p>}
 <form className="flex flex-wrap gap-2" onSubmit={e=>{e.preventDefault();lookup(code)}}><input className="border rounded p-2 flex-1 min-w-48" required placeholder="Quét / nhập mã nhận bỏng nước" value={code} onChange={e=>{setCode(e.target.value);setSelected(null)}} autoComplete="off"/><button disabled={busy} className={button}>Tra cứu mã</button><button type="button" disabled={busy} onClick={()=>setCamera(true)} className="border rounded px-3 py-2">Quét camera</button></form>
 {camera&&<CameraScanner onCode={value=>{setCamera(false);lookup(value)}} onClose={()=>setCamera(false)}/>}
 {selected&&<section className="border rounded-xl p-5 bg-amber-50 space-y-2"><h2 className="font-bold text-lg">Thông tin nhận hàng</h2><p className="break-all text-sm">Booking: {selected.booking_id}</p><p>Trạng thái: <b>{orderLabels[order?.status]||order?.status}</b></p>{order?.items?.map(i=><p key={i.product_id}>{i.quantity} × {i.name} — {money(i.quantity*i.unit_price)}</p>)}<p className="font-bold">Tổng bỏng nước: {money(order?.total)}</p>{eligible&&nextStatus[order.status]?<button className={button} disabled={busy} onClick={()=>advance(order.pickup_code,nextStatus[order.status])}>{nextLabel[order.status]}</button>:<p className="font-semibold text-red-700">{order?.status==='COLLECTED'?'Đơn đã giao, không giao lại.':'Đơn chưa đủ điều kiện giao.'}</p>}</section>}
 <h2 className="font-bold text-lg">Danh sách đơn gần đây</h2><div className="grid lg:grid-cols-2 gap-4">{orders.map(o=><article key={o.booking_id} className="bg-white border rounded-xl p-4 space-y-1"><p className="text-sm break-all">Booking: {o.booking_id}</p><b>{orderLabels[o.status]||o.status}</b>{o.items.map(i=><p key={i.product_id}>{i.quantity} × {i.name}</p>)}<p className="font-bold">{money(o.total)}</p>{['PAID','PREPARING'].includes(o.status)&&<button disabled={busy} onClick={()=>advance(o.pickup_code,nextStatus[o.status])} className={button}>{nextLabel[o.status]}</button>}{o.status==='READY'&&<p className="text-sm text-green-700">Quét mã trên phiếu khách để giao.</p>}</article>)}</div>
 </section>
}

export default function ConcessionOrdersPage(){
 const [branches,setBranches]=useState([]),[id,setId]=useState(''),[loading,setLoading]=useState(true),[busy,setBusy]=useState(false),[error,setError]=useState(''),[reload,setReload]=useState(0)
 useEffect(()=>{
  const controller=new AbortController()
  setLoading(true);setError('')
  concessionService.fulfillmentBranches(controller.signal).then(rows=>{
   if(controller.signal.aborted)return
   setBranches(rows);setId(prev=>rows.some(b=>b.id===prev)?prev:rows.length===1?rows[0].id:'')
  }).catch(e=>{if(!controller.signal.aborted){setBranches([]);setId('');setError(errorText(e))}}).finally(()=>{if(!controller.signal.aborted)setLoading(false)})
  return()=>controller.abort()
 },[reload])
 const branch=branches.find(b=>b.id===id)
 return <AdminLayout><main className="p-6 space-y-5 text-gray-900">
  <header><h1 className="text-2xl font-bold">Giao bỏng nước</h1><p>Chọn rạp làm việc, quét mã nhận hàng và đối chiếu trước khi giao.</p></header>
  <div className="border rounded-xl bg-white p-4 space-y-2">
   <label className="block font-bold">Chi nhánh làm việc{currentStaff().role==='ticket_staff'?<strong className="block p-2">{branch?.code} – {branch?.name}</strong>:<select className="block border rounded p-2 mt-2 min-w-64" value={id} onChange={e=>setId(e.target.value)} disabled={busy||loading}><option value="">Chọn chi nhánh</option>{branches.map(b=><option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}</select>}</label>
   <button className="border rounded px-3 py-2" disabled={busy||loading} onClick={()=>setReload(n=>n+1)}>Làm mới phân công</button>
   {loading?<p>Đang kiểm tra quyền…</p>:!branch&&<p>Chưa chọn hoặc không có chi nhánh được phép giao hàng.</p>}
   {error&&<p className="text-red-700">{error}</p>}
  </div>
  {branch&&!loading&&<FulfillmentWorkspace key={branch.id} branch={branch} onBusy={setBusy}/>}
 </main></AdminLayout>
}
