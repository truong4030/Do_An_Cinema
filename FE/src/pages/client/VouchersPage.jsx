import { useCallback, useEffect, useState } from 'react'
import { FaGift, FaSpinner, FaTicketAlt } from 'react-icons/fa'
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
  const statusCount=(status)=>items.filter(v=>v.claim_status===status).length
  const filters=[['ALL','Tất cả'],['AVAILABLE','Có thể dùng'],['RESERVED','Đang giữ'],['USED','Đã dùng'],['EXPIRED','Hết hạn'],['UNAVAILABLE','Ngừng áp dụng']]
  return <div className="min-h-screen bg-gradient-to-b from-gray-900 via-black to-gray-900 text-white"><Header/>
    <div className="bg-gradient-to-r from-red-900/20 to-purple-900/20 py-16">
      <div className="max-w-7xl mx-auto px-4">
        <h1 className="text-4xl md:text-5xl font-bold text-white mb-4 flex items-center gap-3">
          <FaGift className="text-red-500" />
          {wallet?'Voucher của tôi':'Săn mã giảm giá'}
        </h1>
        <p className="text-gray-300 text-lg">Nhận ưu đãi và sử dụng khi xác nhận đơn đặt vé.</p>
      </div>
    </div>
    <main className="max-w-7xl mx-auto px-4 py-8">
      <div className="flex justify-end mb-6">
        <Link className="inline-flex items-center gap-2 text-red-400 hover:text-red-300 font-semibold" to={wallet?'/vouchers':'/my-vouchers'}>
          <FaTicketAlt />
          {wallet?'Khám phá ưu đãi':'Voucher của tôi'}
        </Link>
      </div>
      {wallet&&<div className="bg-gray-900/80 border border-gray-800 rounded-2xl p-5 mb-8 shadow-xl">
        <h2 className="text-xl font-semibold mb-4">Lọc voucher</h2>
        <div className="flex flex-wrap gap-2">{filters.map(([value,label])=>{const count=value==='ALL'?items.length:statusCount(value);return <button key={value} className={'px-4 py-2 rounded-lg font-medium transition-colors '+(filter===value?'bg-red-600 text-white':'bg-gray-800 text-gray-300 hover:bg-gray-700')} onClick={()=>setFilter(value)}>{label} ({count})</button>})}</div>
      </div>}
      {error&&<p role="alert" className="text-red-300 bg-red-950 border border-red-800 p-3 rounded-xl mb-6">{error}</p>}
      {loading?<div className="flex justify-center items-center py-20"><FaSpinner className="animate-spin text-red-500 text-5xl"/></div>:rows.length===0?<div className="text-center py-20 bg-gray-900/60 border border-gray-800 rounded-2xl"><FaGift className="mx-auto text-gray-600 text-6xl mb-4"/><p className="text-gray-400 text-xl">Chưa có voucher trong danh sách này.</p></div>:
      <div className="grid sm:grid-cols-2 lg:grid-cols-3 gap-6">{rows.map(v=><VoucherCard key={v.id} voucher={v} action={wallet?(v.claim_status==='AVAILABLE'&&<Link to="/showtimes" className="block text-center text-red-400 font-semibold">Sử dụng ngay</Link>):<button type="button" disabled={busy===v.id||claimed.has(v.id)||v.claimed_quantity>=v.total_quantity} onClick={()=>claim(v)} className="w-full px-4 py-2 rounded-lg bg-red-600 hover:bg-red-700 disabled:bg-gray-700 disabled:text-gray-400 transition-colors">{claimed.has(v.id)?'Đã nhận ✓':v.claimed_quantity>=v.total_quantity?'Hết lượt nhận':busy===v.id?'Đang nhận...':'Nhận mã'}</button>}/>)}</div>}
    </main></div>
}
