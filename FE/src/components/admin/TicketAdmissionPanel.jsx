import {useEffect,useRef,useState} from 'react'
import {bookingService} from '../../services/bookingService'
import {formatDateTime} from '../../utils/formatters'

const uuid=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

function Camera({onCode,onClose}){
 const video=useRef(null)
 const [error,setError]=useState('')
 useEffect(()=>{
  let live=true,stream,timer
  async function start(){
   try{
    if(!window.BarcodeDetector||!navigator.mediaDevices?.getUserMedia)throw new Error('Trình duyệt không hỗ trợ quét QR bằng camera. Dùng máy quét USB hoặc nhập mã.')
    const formats=await window.BarcodeDetector.getSupportedFormats()
    if(!formats.includes('qr_code'))throw new Error('Không hỗ trợ QR. Vui lòng nhập mã.')
    const detector=new window.BarcodeDetector({formats:['qr_code']})
    stream=await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:'environment'}},audio:false})
    if(!live){stream.getTracks().forEach(t=>t.stop());return}
    video.current.srcObject=stream
    await video.current.play()
    const loop=async()=>{
     if(!live)return
     try{
      if(video.current?.readyState>=2){
       const codes=await detector.detect(video.current)
       if(!live)return
       const code=codes.map(c=>c.rawValue.trim().toLowerCase()).find(c=>uuid.test(c))
       if(code){onCode(code);return}
      }
     }catch{/* Continue reading until closed. */}
     if(live)timer=window.setTimeout(loop,250)
    }
    loop()
   }catch(e){stream?.getTracks().forEach(t=>t.stop());if(live)setError(e.message)}
  }
  start()
  return()=>{live=false;window.clearTimeout(timer);stream?.getTracks().forEach(t=>t.stop())}
 },[onCode])
 return <div className="border rounded-lg p-3"><video ref={video} muted playsInline className="mx-auto max-h-64 w-full"/>{error&&<p role="alert" className="text-red-700">{error}</p>}<button type="button" onClick={onClose} className="border rounded px-3 py-2 mt-2">Đóng camera</button></div>
}

// Remount on branch change. Each scan requires a deliberate confirmation.
// USB keyboard-wedge scanners and pasted UUIDs use the same server endpoint.
export default function TicketAdmissionPanel({branch,disabled=false,onAccepted,onBusy}){
 const [code,setCode]=useState('')
 const [source,setSource]=useState('MANUAL')
 const [camera,setCamera]=useState(false)
 const [busy,setBusy]=useState(false)
 const [decision,setDecision]=useState(null)
 const [error,setError]=useState('')
 const pending=useRef(false)
 const live=useRef(true)
 const input=useRef(null)
 useEffect(()=>{live.current=true;return()=>{live.current=false}},[])
 // Stable callback for a running camera session.
 const cameraCode=useRef(null)
 if(!cameraCode.current)cameraCode.current=value=>{setCode(value);setSource('QR_CAMERA');setCamera(false);setDecision(null);setError('');input.current?.focus()}
 const submit=async e=>{
  e.preventDefault()
  if(disabled||pending.current||!branch?.can_issue)return
  const id=code.trim().toLowerCase()
  if(!uuid.test(id)){setError('Mã vé phải là UUID hợp lệ trên vé phim.');setDecision(null);return}
  pending.current=true;setBusy(true);onBusy?.(true);setCamera(false);setError('');setDecision(null)
  try{
   const res=await bookingService.markTicketAsUsed(id,branch.id,source)
   if(res.code!==200||res.data?.outcome!=='ACCEPTED'||res.data.branch_id!==branch.id||res.data.ticket_id!==id)throw new Error('Chưa xác nhận được kết quả. Kiểm tra lại trước khi cho khách vào.')
   if(live.current){setDecision({...res.data,message:res.message});onAccepted?.(id);setCode('');input.current?.focus()}
  }catch(e){
   if(!live.current)return
   const data=e.response?.data
   if(data?.data?.branch_id===branch.id)setDecision({...data.data,message:data.message})
   else setError(data?.error||data?.message||e.message||'Không xác nhận được vé')
  }finally{pending.current=false;if(live.current){setBusy(false);onBusy?.(false)}}
 }
 return <section className="bg-white border border-blue-200 rounded-xl p-5 space-y-3">
  <h2 className="font-bold text-xl text-blue-800">Kiểm soát vé vào rạp – {branch.code}</h2>
  <p className="text-gray-600">Quét QR hoặc nhập mã vé phim. Chỉ xác nhận khi khách có mặt tại cửa soát vé. Thời gian vào rạp: từ 30 phút trước giờ chiếu đến trước khi phim kết thúc.</p>
  <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
   <label className="flex-1 min-w-[220px]">Mã vé<input ref={input} value={code} onKeyDown={e=>{if(e.key==='Enter'){e.preventDefault()}}} onChange={e=>{setCode(e.target.value);setDecision(null);setError('');if(source==='QR_CAMERA')setSource('MANUAL')}} disabled={busy||disabled} autoComplete="off" className="block border rounded-lg p-3 w-full" placeholder="UUID trên vé phim"/></label>
   <label>Nguồn nhập<select value={source} onChange={e=>setSource(e.target.value)} disabled={busy||disabled} className="block border rounded-lg p-3"><option value="MANUAL">Nhập mã</option><option value="SCANNER">Máy quét</option>{source==='QR_CAMERA'&&<option value="QR_CAMERA">Camera QR</option>}</select></label>
   <button type="button" onClick={()=>{setCamera(v=>!v);setError('')}} disabled={busy||disabled} className="border rounded-lg px-4 py-3">{camera?'Đóng camera':'Quét QR camera'}</button>
   <button type="submit" disabled={busy||disabled||!code.trim()} className="bg-blue-700 text-white rounded-lg px-4 py-3 disabled:opacity-50">{busy?'Đang xác thực…':'Xác nhận vào rạp'}</button>
  </form>
  {camera&&<Camera onCode={cameraCode.current} onClose={()=>setCamera(false)}/>}
  {error&&<p role="alert" className="bg-red-50 text-red-800 rounded p-3">{error}</p>}
  {decision&&<div role="status" className={'rounded-lg p-4 space-y-1 '+(decision.outcome==='ACCEPTED'?'bg-green-50 text-green-800':'bg-red-50 text-red-800')}>
   <p className="font-bold text-xl">{decision.outcome==='ACCEPTED'?'CHO PHÉP VÀO RẠP':'KHÔNG CHO PHÉP VÀO RẠP'}</p>
   <p>{decision.message}</p>
   {decision.movie_title&&<p>{decision.movie_title} · Phòng {decision.room_number} · Ghế {decision.seat_label}</p>}
   {decision.start_time&&<p>Suất chiếu: {formatDateTime(decision.start_time)}</p>}
   {decision.checked_at&&<p>Kiểm tra lúc: {formatDateTime(decision.checked_at)}</p>}
  </div>}
 </section>
}
