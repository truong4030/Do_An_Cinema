import {useEffect,useState} from 'react'
import {has} from '../../services/permissionService'
import {cinemaService} from '../../services/cinemaService'
import {errorText} from '../../services/concessionService'

const money=n=>Number(n).toLocaleString('vi-VN')+' đ'
const field='w-full rounded border border-gray-300 p-2'
export default function BranchInventory({branch}){
 const [data,setData]=useState(null),[selected,setSelected]=useState(null),[form,setForm]=useState(null)
 const [error,setError]=useState(''),[notice,setNotice]=useState(''),[busy,setBusy]=useState(false),[reload,setReload]=useState(0)
 const draft=branch.status==='DRAFT'
 const editable=has('stock_manage')||has('stock_price')
 useEffect(()=>{
  let live=true
  setData(null);setError('')
  cinemaService.inventory(branch.id).then(d=>{if(live)setData(d)}).catch(e=>{if(live)setError(errorText(e))})
  return()=>{live=false}
 },[branch.id,reload])
 const select=p=>{setSelected(p);setForm({price:p.price,stock:p.stock,enabled:p.enabled,revision:p.revision,reason:''});setError('');setNotice('')}
 const save=async e=>{
  e.preventDefault()
  const price=Number(form.price),stock=Number(form.stock)
  if(form.price===''||form.stock===''||!Number.isInteger(price)||price<1||price>10000000||!Number.isInteger(stock)||stock<0||stock>1000000||!form.reason.trim()){setError('Nhập giá, số lượng và lý do hợp lệ.');return}
  if(!window.confirm('Cập nhật kho của '+branch.name+'?'))return
  setBusy(true);setError('');setNotice('')
  try{await cinemaService.saveInventory(branch.id,selected.id,{...form,price,stock});setSelected(null);setForm(null);setNotice('Đã lưu kho riêng của chi nhánh.');setReload(n=>n+1)}
  catch(e){setError(errorText(e))}
  finally{setBusy(false)}
 }
 return <section className="bg-white border rounded-xl p-5 space-y-3">
  <h2 className="font-bold text-lg">{draft?'Thiết lập kho bỏng nước':'Kho bỏng nước '+branch.code}</h2>
  <p className="text-sm text-gray-600">{draft?'Giá và tồn kho riêng. Sản phẩm chưa cấu hình có số lượng 0; giá gợi ý từ danh mục chung. Chưa cho khách đặt hàng.':(editable?'Kho đang bán của riêng chi nhánh. Tải lại trước khi điều chỉnh.':'Bạn đang xem kho ở chế độ chỉ đọc.')}</p>

  {error&&<p role="alert" className="bg-red-50 text-red-700 p-2">{error}</p>}
  {notice&&<p role="status" className="bg-green-50 text-green-800 p-2">{notice}</p>}
  <button type="button" disabled={busy} className="text-blue-700 underline" onClick={()=>{setSelected(null);setForm(null);setReload(n=>n+1)}}>Tải lại kho</button>
  {!data&&!error&&<p>Đang tải kho…</p>}
  {data&&<><div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr><th>Sản phẩm</th><th>Giá</th><th>Số lượng</th><th>Trạng thái</th>{editable&&<th>Thao tác</th>}</tr></thead><tbody>{data.products.map(p=><tr key={p.id} className="border-t"><td className="py-3">{p.name}</td><td>{money(p.price)}</td><td>{p.stock}</td><td>{!p.configured?'Chưa thiết lập':p.enabled?(draft?'Dự kiến bán':'Đang bán'):'Tắt'}</td>{editable&&<td><button type="button" disabled={busy} className="text-blue-700 underline" onClick={()=>select(p)}>Điều chỉnh</button></td>}</tr>)}</tbody></table></div>
  {editable&&selected&&<form onSubmit={save} className="border rounded-lg p-3 space-y-3"><h3 className="font-semibold">{selected.name}</h3><div className="grid md:grid-cols-2 gap-3"><label>Giá bán (VNĐ)<input className={field} type="number" min="1" max="10000000" required disabled={!has('stock_price')} value={form.price} onChange={e=>setForm(p=>({...p,price:e.target.value}))}/></label><label>Tồn kho<input className={field} type="number" min="0" max="1000000" required disabled={!has('stock_manage')} value={form.stock} onChange={e=>setForm(p=>({...p,stock:e.target.value}))}/></label></div><label><input type="checkbox" disabled={!has('stock_manage')} checked={form.enabled} onChange={e=>setForm(p=>({...p,enabled:e.target.checked}))}/> {draft?'Dự kiến kinh doanh khi chi nhánh được mở bán':'Cho phép bán tại chi nhánh'}</label><label className="block">Lý do điều chỉnh<input className={field} maxLength={250} required value={form.reason} onChange={e=>setForm(p=>({...p,reason:e.target.value}))}/></label><button disabled={busy} className="bg-blue-600 text-white rounded px-4 py-2 disabled:opacity-50">Lưu kho chi nhánh</button></form>}
  {has('stock_history')&&<details><summary className="cursor-pointer font-semibold">Lịch sử xuất nhập (100 mục gần nhất)</summary>
   {!data.movements?.length&&<p>Chưa có biến động.</p>}
   {data.movements?.map(m=><p key={m.id} className="py-2 text-sm border-t">{new Date(m.created_at).toLocaleString('vi-VN')} · {m.name} · <b>{m.delta>0?'+':''}{m.delta}</b> · {m.actor_name} · {m.reason}</p>)}</details>}
  {has('stock_history')&&branch.code!=='HQ001'&&<details><summary className="cursor-pointer font-semibold">Nhật ký điều chỉnh (100 mục gần nhất)</summary><div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr><th>Thời gian</th><th>Sản phẩm</th><th>Tồn trước → sau</th><th>Giá trước → sau</th><th>Người thực hiện / lý do</th></tr></thead><tbody>{data.logs.map(l=><tr key={l.id} className="border-t"><td className="py-2">{new Date(l.created_at).toLocaleString('vi-VN',{timeZone:'Asia/Ho_Chi_Minh'})}</td><td>{l.product_name}</td><td>{l.old_stock} → {l.new_stock}</td><td>{l.old_price==null?'—':money(l.old_price)} → {money(l.new_price)}</td><td>{l.actor_name} · {l.reason}</td></tr>)}</tbody></table></div></details>}</>}
 </section>
}
