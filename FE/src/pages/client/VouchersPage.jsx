import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import Header from '../../components/Header'
import VoucherCard from '../../components/voucher/VoucherCard'
import { voucherService, errorText } from '../../services/voucherService'

export default function VouchersPage({ wallet = false }) {
  const [items,setItems]=useState([])
  const [claimed,setClaimed]=useState(new Set())
  const [loading,setLoading]=useState(true)
  const [error,setError]=useState('')
  const [busy,setBusy]=useState('')
  const [filter,setFilter]=useState('ALL')
  const navigate=useNavigate()
  const load=useCallback(async()=>{
    setLoading(true);setError('')
    try {
      const [list,mine]=await Promise.all([
        wallet ? voucherService.mine() : voucherService.list(),
        !wallet && localStorage.getItem('token') ? voucherService.mine() : Promise.resolve([]),
      ])
      setItems(list||[]);setClaimed(new Set((mine||[]).map(v=>v.id)))
    } catch(e){setError(errorText(e))} finally {setLoading(false)}
  },[wallet])
  useEffect(()=>{load()},[load])
  async function claim(v){
    if(!localStorage.getItem('token')) {navigate('/login');return}
    setBusy(v.id);setError('')
    try {await voucherService.claim(v.id);await load()} catch(e){setError(errorText(e))} finally{setBusy('')}
  }
  const rows=items.filter(v=>!wallet||filter==='ALL'||v.claim_status===filter)
  return <div className="min-h-screen bg-black text-white"><Header/>
    <main className="max-w-7xl mx-auto px-5 py-10">
      <div className="flex flex-wrap justify-between gap-4 items-end mb-8">
        <div><p className="text-red-400 font-bold">HQ CINEMA · ƯU ĐÃI</p><h1 className="text-3xl font-bold mt-2">{wallet?'Voucher của tôi':'Săn mã giảm giá'}</h1>
        <p className="text-gray-400 mt-2">Nhận ưu đãi và sử dụng khi xác nhận đơn đặt vé.</p></div>
        <Link className="text-red-400 hover:underline" to={wallet?'/vouchers':'/my-vouchers'}>{wallet?'Khám phá ưu đãi':'Voucher của tôi →'}</Link>
      </div>
      {wallet&&<div className="flex flex-wrap gap-2 mb-6">{[['ALL','Tất cả'],['AVAILABLE','Có thể dùng'],['RESERVED','Đang giữ'],['USED','Đã dùng'],['EXPIRED','Hết hạn'],['UNAVAILABLE','Ngừng áp dụng']].map(([value,label])=><button key={value} className={'px-4 py-2 rounded-lg '+(filter===value?'bg-red-600':'bg-gray-800')} onClick={()=>setFilter(value)}>{label}</button>)}</div>}
      {error&&<p role="alert" className="text-red-300 bg-red-950 p-3 rounded mb-4">{error}</p>}
      {loading?<p>Đang tải ưu đãi...</p>:rows.length===0?<p className="text-gray-400">Chưa có voucher trong danh sách này.</p>:
      <div className="grid sm:grid-cols-2 lg:grid-cols-3 gap-5">{rows.map(v=><VoucherCard key={v.id} voucher={v} action={wallet?(v.claim_status==='AVAILABLE'&&<Link to="/showtimes" className="block text-center text-red-400 font-semibold">Sử dụng ngay</Link>):<button type="button" disabled={busy===v.id||claimed.has(v.id)||v.claimed_quantity>=v.total_quantity} onClick={()=>claim(v)} className="w-full px-4 py-2 rounded-lg bg-red-600 disabled:bg-gray-700 disabled:text-gray-400">{claimed.has(v.id)?'Đã nhận ✓':v.claimed_quantity>=v.total_quantity?'Hết lượt nhận':busy===v.id?'Đang nhận...':'Nhận mã'}</button>}/>)}</div>}
    </main></div>
}
