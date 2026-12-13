import {useEffect,useState} from 'react'
import {Link} from 'react-router-dom'
import Header from '../../components/Header'
import Footer from '../../components/Footer'
import {cinemaService} from '../../services/cinemaService'
import {errorText} from '../../services/concessionService'
export default function CinemasPage(){
 const [branches,setBranches]=useState([]),[loading,setLoading]=useState(true),[error,setError]=useState('')
 useEffect(()=>{let live=true;cinemaService.listPublic().then(rows=>{if(live)setBranches(rows)}).catch(e=>{if(live)setError(errorText(e))}).finally(()=>{if(live)setLoading(false)});return()=>{live=false}},[])
 return <div className="min-h-screen bg-gray-900 text-white"><Header/><main className="max-w-6xl mx-auto px-5 py-12"><h1 className="text-3xl font-bold mb-2">Rạp chiếu HQ Cinema</h1><p className="text-gray-300 mb-6">Danh sách chi nhánh đang mở bán.</p>{loading&&<p>Đang tải danh sách rạp…</p>}{error&&<p role="alert" className="text-red-300">{error}</p>}{!loading&&!error&&!branches.length&&<p>Chưa có rạp mở bán.</p>}<div className="grid md:grid-cols-2 gap-4">{branches.map(b=><article key={b.id} className="rounded-xl bg-gray-800 p-5 border border-gray-700">{b.image_url&&<img src={b.image_url} alt={b.name} loading="lazy" className="w-full h-44 object-cover rounded-lg mb-4"/>}<h2 className="text-xl font-bold">{b.name}</h2><p className="text-sm text-gray-300">{b.address||'Địa chỉ đang cập nhật'}{b.city?' · '+b.city:''}</p>{b.phone&&<p>Hotline: {b.phone}</p>}<Link className="inline-block mt-4 bg-red-600 rounded px-4 py-2 text-white" to={'/showtimes?branch_id='+encodeURIComponent(b.id)}>Xem lịch chiếu</Link></article>)}</div></main><Footer/></div>
}
