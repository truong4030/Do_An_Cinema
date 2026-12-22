import { concessionService, money } from '../services/concessionService'
import { qrSvg } from './ticketQr'

export const orderLabels = {RESERVED:'Chờ thanh toán / đối soát',PAID:'Đã thanh toán – chưa chuẩn bị',PREPARING:'Đang chuẩn bị',READY:'Sẵn sàng nhận',COLLECTED:'Đã nhận bỏng nước',CANCELLED:'Đã hủy'}
export const canPrintFood = summary => Boolean(summary?.paid && summary.booking_status==='CONFIRMED' && summary.order?.total>0 && summary.order?.pickup_code && ['PAID','PREPARING','READY'].includes(summary.order.status))
export const showtimeText = summary => {
 const date=new Date(summary?.showtime_start||'')
 if(!Number.isFinite(date.getTime()))return 'Chưa xác định'
 return new Intl.DateTimeFormat('vi-VN',{timeZone:'Asia/Ho_Chi_Minh',year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',hourCycle:'h23'}).format(date)
}
const esc = v => String(v??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'",'&#039;')
const row=(label,value)=>'<div class="row"><span>'+esc(label)+'</span><strong>'+esc(value)+'</strong></div>'
const header=title=>'<header><h1>HQ CINEMA</h1><h2>'+esc(title)+'</h2></header>'
const qr=(id,label)=>'<div class="qr">'+qrSvg(id)+'<p>'+esc(label)+'</p><code>'+esc(id)+'</code></div>'
const movieSlip=(ticket,summary)=>'<section class="slip">'+header('VÉ XEM PHIM')+
 row('Chi nhánh',summary.branch_code+' – '+summary.branch_name)+row('Địa chỉ',summary.branch_address)+row('Phim',ticket.movie_title||'N/A')+row('Suất chiếu',showtimeText(summary))+row('Phòng',summary.room_number)+
 row('Ghế',(ticket.seat_row||'')+(ticket.seat_number||''))+row('Loại ghế',ticket.seat_type||'')+
 (summary.seat_prices?.[ticket.seat_id]!=null?row('Giá ghế',money(summary.seat_prices[ticket.seat_id])):'')+
 row('Mã đặt vé',summary.booking_id)+qr(ticket.id,'Mã vé vào rạp')+
 '<footer>Vui lòng xuất trình tại cửa soát vé. Mỗi mã vé chỉ sử dụng một lần.</footer></section>'
const foodSlip=summary=>'<section class="slip">'+header('PHIẾU NHẬN BỎNG NƯỚC')+
 row('Chi nhánh',summary.branch_code+' – '+summary.branch_name)+row('Địa chỉ',summary.branch_address)+row('Mã đặt vé',summary.booking_id)+
 (summary.order.items||[]).map(i=>row(i.quantity+' × '+i.name,money(i.quantity*i.unit_price))).join('')+
 row('Tổng tiền bỏng nước',money(summary.order.total))+
 '<p class="paid">ĐÃ THANH TOÁN – KHÔNG THU TIỀN LẦN NỮA</p>'+
 qr(summary.order.pickup_code,'Mã nhận hàng')+
 '<footer>Xuất trình tại quầy bỏng nước. Chỉ nhận hàng một lần. Bản in lại dùng cùng mã.</footer></section>'

export async function printTickets(tickets,bookingId,mode='ALL',paper='80mm',branchId=tickets[0]?.branch_id){
 if(!bookingId||!branchId||!['ALL','MOVIE','CONCESSION'].includes(mode))throw new Error('Thiếu thông tin in')
 if(!['80mm','A4'].includes(paper))throw new Error('Khổ giấy không hợp lệ')
 const movies=mode!=='CONCESSION'
 if(movies&&(!tickets.length||tickets.some(t=>t.booking_id!==bookingId||t.branch_id!==branchId)))throw new Error('Danh sách vé không hợp lệ')
 // Verify and record the request server-side immediately before opening print dialog.
 // No silent fallback to a movie-only print when food loading fails.
 const summary=await concessionService.logPrint(bookingId,movies?tickets.map(t=>t.id):[],mode,branchId)
 if(summary.branch_id!==branchId||summary.booking_id!==bookingId)throw new Error('Thông tin chi nhánh không khớp')
 const slips=movies?tickets.map(t=>movieSlip(t,summary)):[]
 if(mode!=='MOVIE'){
  if(!canPrintFood(summary))throw new Error('Phiếu bỏng nước không còn đủ điều kiện in')
  slips.push(foodSlip(summary))
 }
 const cut='<div class="cut">✂ &nbsp; CẮT / TÁCH TẠI ĐÂY</div>'
 const pageSize=paper==='A4'?'A4':'auto'
 const html='<!DOCTYPE html><html lang="vi"><head><meta charset="UTF-8"><title>HQ Cinema – Xuất vé</title><style>'+
 '@page{size:'+pageSize+';margin:'+(paper==='A4'?'12mm':'2mm')+'}'+
 '*{box-sizing:border-box}body{margin:0;color:#111;background:#fff;font:12px Arial,sans-serif}'+
 '.slip{width:'+(paper==='A4'?'100mm':'72mm')+';max-width:100%;margin:0 auto;padding:3mm;border:1px solid #bbb;break-inside:avoid;page-break-inside:avoid}'+
 'header{text-align:center;border-bottom:1px solid #222;margin-bottom:8px}h1{font-size:18px;margin:3px}h2{font-size:14px;margin:5px}'+
 '.row{display:flex;justify-content:space-between;gap:6px;padding:5px 0;border-bottom:1px solid #ddd;overflow-wrap:anywhere}.row strong{text-align:right;max-width:62%}'+
 '.qr{text-align:center;margin:8px 0}.qr svg{display:block;margin:auto;width:32mm;height:32mm}.qr p{margin:2px}.qr code{font:10px monospace;overflow-wrap:anywhere}'+
 '.paid{text-align:center;font-weight:bold}footer{text-align:center;font-size:10px;margin-top:8px}.cut{max-width:100mm;margin:5mm auto;border-top:1px dashed #000;text-align:center;font-size:10px;padding-top:3mm}'+
 (paper==='A4'?'.cut{display:none}.slip+.cut+.slip{break-before:page;page-break-before:always}':'')+
 '@media print{body{margin:0}}'+'</style></head><body>'+slips.join(cut)+'</body></html>'
 const frame=document.createElement('iframe')
 frame.title='In vé HQ Cinema'
 frame.style.cssText='position:fixed;left:-10000px;top:0;width:800px;height:1200px;border:0'
 document.body.appendChild(frame)
 try{
  const win=frame.contentWindow
  win.document.open();win.document.write(html);win.document.close()
  const cleanup=()=>frame.remove()
  win.addEventListener('afterprint',cleanup,{once:true})
  await new Promise(resolve=>window.setTimeout(resolve,150))
  win.focus();win.print()
  window.setTimeout(cleanup,600000)
 }catch(err){frame.remove();throw err}
}
// Compatibility for existing single-ticket callers; explicitly choose the
// safe combined mode only when a verified, claimable food order exists.
export async function printTicket(ticket,_order=null,bookingId=ticket.booking_id){
 const summary=await concessionService.staffBooking(bookingId,ticket.branch_id)
 if(summary.order?.total>0&&!canPrintFood(summary)&&summary.order.status!=='COLLECTED'&&summary.order.status!=='CANCELLED')throw new Error('Phiếu bỏng nước chưa sẵn sàng, vui lòng kiểm tra lại')
 return printTickets([ticket],bookingId,canPrintFood(summary)?'ALL':'MOVIE','80mm')
}
