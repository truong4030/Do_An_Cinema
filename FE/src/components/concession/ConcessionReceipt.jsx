import {useEffect,useState} from 'react'
import {concessionService,money} from '../../services/concessionService'
export default function ConcessionReceipt({bookingId}){
 const [order,setOrder]=useState(null)
 useEffect(()=>{let live=true;const load=()=>concessionService.order(bookingId).then(o=>live&&setOrder(o)).catch(()=>{});load();const timer=setInterval(load,5000);return()=>{live=false;clearInterval(timer)}},[bookingId])
 if(!order?.total)return null
 return <section className="border rounded-xl p-4 mt-4"><h3 className="font-bold text-lg">Phiếu nhận bỏng nước</h3>{order.items.map(i=><p key={i.product_id}>{i.quantity} × {i.name} — {money(i.quantity*i.unit_price)}</p>)}<p>Tổng: {money(order.total)}</p><p>Trạng thái: {({RESERVED:'Chờ thanh toán',PAID:'Đã thanh toán',PREPARING:'Đang chuẩn bị',READY:'Sẵn sàng',COLLECTED:'Đã nhận',CANCELLED:'Đã hủy'})[order.status]}</p>{order.pickup_code&&order.status!=='CANCELLED'&&<div className="mt-3"><p>Đưa mã này cho nhân viên tại quầy:</p><code className="break-all select-all">{order.pickup_code}</code></div>}</section>
}
