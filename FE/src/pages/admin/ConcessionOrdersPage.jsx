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
  // eslint-disable-next-line react-hooks/exhaustive-deps
 },[])
 return <section className="border rounded p-3 mb-4"><video ref={video} playsInline muted className="max-h-64 mx-auto w-full"/>{error&&<p className="text-red-700">{error}</p>}<button className="border rounded px-3 py-2 mt-2" onClick={onClose}>Đóng camera</button></section>
}
const nextStatus={PAID:'PREPARING',PREPARING:'READY',READY:'COLLECTED'}
const nextLabel={PAID:'Bắt đầu chuẩn bị',PREPARING:'Đã chuẩn bị xong',READY:'Xác nhận đã giao'}
export default function ConcessionOrdersPage(){
 const [orders,setOrders]=useState([]),[code,setCode]=useState(''),[selected,setSelected]=useState(null)
 const [error,setError]=useState(''),[success,setSuccess]=useState(''),[busy,setBusy]=useState(false),[camera,setCamera]=useState(false)
 const load=async()=>{try{setOrders(await concessionService.orders())}catch(e){setError(errorText(e))}}
 useEffect(()=>{load();const timer=setInterval(load,10000);return()=>clearInterval(timer)},[])
 const lookup=async raw=>{
  setBusy(true);setError('');setSuccess('');setSelected(null)
  try{setSelected(await concessionService.lookup(raw.trim()));setCode(raw.trim())}catch(e){setError(errorText(e))}finally{setBusy(false)}
 }
 const advance=async(c,status)=>{
  if(status==='COLLECTED'&&!window.confirm('Xác nhận đã giao đủ sản phẩm cho khách? Không thể nhận lại lần thứ hai.'))return
  setBusy(true);setError('');setSuccess('')
  try{
   await concessionService.fulfill(c,status)
   setSuccess(status==='COLLECTED'?'Đã giao bỏng nước. Mã này không thể nhận lần nữa.':'Đã cập nhật trạng thái.')
   if(selected&&code) setSelected(await concessionService.lookup(code.trim()))
   await load()
  }catch(e){setError(errorText(e));if(selected&&code){try{setSelected(await concessionService.lookup(code.trim()))}catch{setSelected(null)}}}finally{setBusy(false)}
 }
 const order=selected?.order
 const eligible=selected?.paid&&selected.booking_status==='CONFIRMED'&&order?.pickup_code
 const button='px-4 py-2 bg-blue-600 text-white rounded disabled:bg-gray-300'
 return <AdminLayout><main className="p-6 space-y-5 text-gray-900">
 <header><h1 className="text-2xl font-bold">Giao bỏng nước</h1><p>Quét hoặc nhập mã trên phiếu, đối chiếu hàng rồi xác nhận giao.</p></header>
 {error&&<p role="alert" className="bg-red-50 text-red-700 p-3 rounded">{error}</p>}
 {success&&<p className="bg-green-50 text-green-700 p-3 rounded">{success}</p>}
 <form className="flex flex-wrap gap-2" onSubmit={e=>{e.preventDefault();lookup(code)}}><input className="border rounded p-2 flex-1 min-w-48" required placeholder="Quét / nhập mã nhận bỏng nước" value={code} onChange={e=>{setCode(e.target.value);setSelected(null)}} autoComplete="off"/><button disabled={busy} className={button}>Tra cứu mã</button><button type="button" disabled={busy} onClick={()=>setCamera(true)} className="border rounded px-3 py-2">Quét camera</button></form>
 {camera&&<CameraScanner onCode={value=>{setCamera(false);lookup(value)}} onClose={()=>setCamera(false)}/>}
 {selected&&<section className="border rounded-xl p-5 bg-amber-50 space-y-2"><h2 className="font-bold text-lg">Thông tin nhận hàng</h2><p className="break-all text-sm">Booking: {selected.booking_id}</p><p>Trạng thái: <b>{orderLabels[order?.status]||order?.status}</b></p>{order?.items?.map(i=><p key={i.product_id}>{i.quantity} × {i.name} — {money(i.quantity*i.unit_price)}</p>)}<p className="font-bold">Tổng bỏng nước: {money(order?.total)}</p>{eligible&&nextStatus[order.status]?<button className={button} disabled={busy} onClick={()=>advance(order.pickup_code,nextStatus[order.status])}>{nextLabel[order.status]}</button>:<p className="font-semibold text-red-700">{order?.status==='COLLECTED'?'Đơn đã giao, không giao lại.':'Đơn chưa đủ điều kiện giao.'}</p>}</section>}
 <h2 className="font-bold text-lg">Danh sách đơn gần đây</h2><div className="grid lg:grid-cols-2 gap-4">{orders.map(o=><article key={o.booking_id} className="bg-white border rounded-xl p-4 space-y-1"><p className="text-sm break-all">Booking: {o.booking_id}</p><b>{orderLabels[o.status]||o.status}</b>{o.items.map(i=><p key={i.product_id}>{i.quantity} × {i.name}</p>)}<p className="font-bold">{money(o.total)}</p>{['PAID','PREPARING'].includes(o.status)&&<button disabled={busy} onClick={()=>advance(o.pickup_code,nextStatus[o.status])} className={button}>{nextLabel[o.status]}</button>}{o.status==='READY'&&<p className="text-sm text-green-700">Quét mã trên phiếu khách để giao.</p>}</article>)}</div>
 </main></AdminLayout>
}
