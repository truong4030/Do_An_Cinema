import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { FaArrowLeft, FaSave } from 'react-icons/fa'
import { withOperations } from '../../components/admin/OperationScope'
import { inVietnam, operationMessage, vietnamTime } from '../../services/cinemaOperations'

const field = 'mt-2 w-full border border-slate-300 rounded-lg px-3 py-2.5 bg-white font-normal text-slate-900 focus:ring-2 focus:ring-blue-600 disabled:bg-slate-50 read-only:bg-slate-50'
const ready = room => room.status === 'ACTIVE' && room.available_seats > 0 &&
  room.actual_seats === room.capacity

function ShowtimeFormPage({ showtimeService, scoped, branch }) {
  const {id} = useParams()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const [options, setOptions] = useState(null)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [form, setForm] = useState({
    movie_id:'', room_id:'', format:'2D', start_time:'', base_price:''
  })
  const fromTimeline = params.get('startTime')
  const preselect = params.get('roomId')
  const listPath = scoped('/admin/showtimes')

  useEffect(() => {
    let live = true
    Promise.all([showtimeService.options(), id && showtimeService.getShowtimeById(id)])
      .then(([choices, record]) => {
        if (!live) return
        if (id && !record.editable) throw new Error('Suất đã bắt đầu, đã hủy hoặc có giao dịch. Bạn chỉ có thể xem thông tin.')
        const room = choices.rooms.find(r=>r.id===(record?.room_id||preselect) && ready(r))
        const movie = choices.movies.find(m=>m.id===record?.movie_id)
        const initial = /^\d{4}-\d\d-\d\dT\d\d:\d\d$/.test(fromTimeline) ? fromTimeline : ''
        setForm({
          room_id:room?.id||'', movie_id:movie?.id||'',
          start_time:record ? vietnamTime(record.start_time) : initial,
          base_price:record?.base_price||'',
          format:room?.room_type==='IMAX' ? 'IMAX' : record?.format==='3D' ? '3D' : '2D'
        })
        setOptions(choices)
      }).catch(err=>{if(live)setError(operationMessage(err))})
    return () => {live=false}
  },[id, showtimeService, fromTimeline, preselect])

  const movie = options?.movies.find(m=>m.id===form.movie_id)
  const room = options?.rooms.find(r=>r.id===form.room_id)
  const start = form.start_time && inVietnam(form.start_time)
  const end = start && movie && Number.isFinite(+start) ? vietnamTime(+start+movie.duration*60000) : ''
  const formats = room?.room_type==='IMAX' ? ['IMAX'] : ['2D','3D']
  const change = e => setForm({...form,[e.target.name]:e.target.value})

  async function save(e) {
    e.preventDefault()
    if (!movie || !room || !ready(room) || !end || saving) return
    if (+start<=Date.now()) return setError('Chọn giờ bắt đầu trong tương lai.')
    setSaving(true)
    setError('')
    try {
      const payload = {...form,base_price:Number(form.base_price),start_time:start.toISOString()}
      if (id) await showtimeService.updateShowtime(id,payload)
      else await showtimeService.createShowtime(payload)
      navigate(fromTimeline ? scoped('/admin/showtimes?view=timeline&date='+form.start_time.slice(0,10)) : listPath)
    } catch (err) {
      setError(operationMessage(err))
      setSaving(false)
    }
  }

  return <div className="space-y-5">
    <Link to={listPath} className="inline-flex items-center gap-2 text-blue-700"><FaArrowLeft/> Lịch chiếu</Link>
    <h1 className="text-2xl font-bold">{id?'Chỉnh sửa lịch chiếu':'Thêm lịch chiếu mới'}</h1>
    {!options && !error && <p>Đang tải phim và phòng chiếu…</p>}
    {error && <p role="alert" className="rounded-lg bg-red-50 border border-red-200 p-4 text-red-800">{error}</p>}
    {options && <form onSubmit={save} className="rounded-xl bg-white border p-5 md:p-7 shadow-sm space-y-6">
      {!options.movies.length && <p role="alert">Chưa có phim đang chiếu hoặc sắp chiếu phù hợp.</p>}
      {!options.rooms.some(ready) && <p role="alert">Chưa có phòng hoạt động đủ ghế khả dụng tại {branch.code}.</p>}
      <fieldset disabled={saving} className="grid grid-cols-1 md:grid-cols-2 gap-5 text-slate-700 font-medium">
        <label>Phim
          <select id="movie_id" name="movie_id" className={field} value={form.movie_id} onChange={change} required>
            <option value="">Chọn phim</option>
            {options.movies.map(m=><option key={m.id} value={m.id}>{m.title} · {m.duration} phút</option>)}
          </select>
        </label>
        <label>Phòng chiếu
          <select id="room_id" name="room_id" className={field} required value={form.room_id} onChange={e=>{
            const next=options.rooms.find(r=>r.id===e.target.value)
            setForm({...form,room_id:e.target.value,format:next?.room_type==='IMAX'?'IMAX':form.format==='IMAX'?'2D':form.format})
          }}>
            <option value="">Chọn phòng</option>
            {options.rooms.map(r=><option key={r.id} value={r.id} disabled={!ready(r)}>Phòng {r.room_number} · {r.room_type} · {r.available_seats}/{r.capacity} ghế khả dụng{ready(r)?'':' · Chưa sẵn sàng'}</option>)}
          </select>
        </label>
        <label>Bắt đầu (giờ Việt Nam)
          <input type="datetime-local" id="start_time" name="start_time" className={field} required min={vietnamTime(Date.now())} step="60" value={form.start_time} onChange={change}/>
        </label>
        <label>Kết thúc theo thời lượng phim
          <input type="datetime-local" id="end_time" readOnly className={field} value={end}/>
        </label>
        <label>Định dạng
          <select id="format" name="format" className={field} value={form.format} onChange={change} required>
            {formats.map(f=><option key={f}>{f}</option>)}
          </select>
        </label>
        <label>Giá vé cơ bản (đồng)
          <input type="number" id="base_price" name="base_price" min="2" max="10000000" step="2" value={form.base_price} onChange={change} className={field} required/>
          <span className="block mt-1 text-sm font-normal">Nhập số chẵn để tính giá vé VIP và ghế đôi.</span>
        </label>
      </fieldset>
      <div className="rounded-lg bg-blue-50 px-4 py-3 text-blue-900">
        <p className="font-semibold">{branch.code} – {branch.name}{room&&' · Phòng '+room.room_number}</p>
        <p className="text-sm">Giữa hai suất cùng phòng cần ít nhất 15 phút để chuyển suất.</p>
      </div>
      <div className="flex justify-end items-center gap-5">
        <Link to={listPath}>Quay lại</Link>
        <button className="inline-flex gap-2 items-center rounded-lg bg-blue-600 text-white px-5 py-3 font-semibold disabled:opacity-50"
          disabled={saving||!movie||!room||!end} type="submit"><FaSave/>{saving?'Đang lưu…':id?'Lưu thay đổi':'Tạo lịch chiếu'}</button>
      </div>
    </form>}
  </div>
}

export default withOperations('showtimes',ShowtimeFormPage)
