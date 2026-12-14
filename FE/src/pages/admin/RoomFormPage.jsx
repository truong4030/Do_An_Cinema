import { useEffect, useState } from 'react'
import { FaArrowLeft, FaSave } from 'react-icons/fa'
import { useNavigate, useParams } from 'react-router-dom'
import { withOperations } from '../../components/admin/OperationScope'
import { operationMessage } from '../../services/cinemaOperations'
import {ROOM_TEMPLATES,buildSeatPreview} from '../../constants/roomTemplates'
import SeatGrid from '../../components/SeatGrid'

const RoomFormPage = ({ roomService, scoped, branch }) => {
  const go = useNavigate()
  const navigate = path => go(scoped(path))
  const { id } = useParams()
  const isEditing = Boolean(id)

  const [formData, setFormData] = useState({
    room_number: '',
    capacity: '150',
    room_type: 'STANDARD',
    status: 'ACTIVE',
  })
  const [custom,setCustom]=useState(false)
  const [existing,setExisting]=useState(null)
  const preview=buildSeatPreview(formData.room_type,formData.capacity)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const roomTypes = roomService.getRoomTypes()
  const roomStatuses = roomService.getRoomStatuses()

  useEffect(() => {
    if (isEditing) {
      fetchRoom()
    }
  }, [id, isEditing])

  const fetchRoom = async () => {
    try {
      setLoading(true)
      const response = await roomService.getRoomById(id)

      if (response.success) {
        const room = response.data
        setExisting(room)
        setFormData({
          room_number: room.room_number.toString(),
          capacity: room.capacity.toString(),
          room_type: room.room_type,
          status: room.status,
        })
      } else {
        setError('Không thể tải thông tin phòng')
      }
    } catch (err) {
      setError(operationMessage(err))
      console.error('Error fetching room:', err)
    } finally {
      setLoading(false)
    }
  }

  const handleSubmit = async (e) => {
    e.preventDefault()

    if (!formData.room_number || !formData.capacity) {
      setError('Vui lòng điền đầy đủ thông tin bắt buộc')
      return
    }

    const roomNumber = parseInt(formData.room_number)
    const capacity = parseInt(formData.capacity)

    if (roomNumber <= 0) {
      setError('Số phòng phải lớn hơn 0')
      return
    }

    if (!Number.isInteger(Number(formData.capacity)) || capacity <= 0 || capacity>500) {
      setError('Sức chứa phải là số nguyên từ 1 đến 500')
      return
    }

    try {
      setLoading(true)
      setError('')

      const requestData = {
        room_number: roomNumber,
        capacity: capacity,
        room_type: formData.room_type,
      }

      if (isEditing) {
        if (!existing) return
        if (existing.room_type!==formData.room_type || existing.capacity!==capacity) {
          if (!window.confirm(`${branch.code} · Tạo lại sơ đồ và thay thế toàn bộ thiết lập ghế của phòng ${existing.room_number}?`)) return
          requestData.rebuild = true
        }
        requestData.status = formData.status
        const result=await roomService.updateRoom(id, requestData)
        if(!result.success)throw new Error(result.message||'Không thể cập nhật phòng')
      } else {
        const result=await roomService.createRoom(requestData)
        if(!result.success)throw new Error(result.message||'Không thể tạo phòng')
      }

      navigate('/admin/rooms')
    } catch (err) {
      if (err.response?.data?.message?.includes('already exists')) {
        setError('Số phòng này đã tồn tại')
      } else {
        setError(err.response?.data?.message||err.message||'Không thể lưu phòng')
      }
      console.error('Error saving room:', err)
    } finally {
      setLoading(false)
    }
  }

  const handleChange = (e) => {
    const { name, value } = e.target
    setFormData(prev=>{
      const next={...prev,[name]:value}
      if(!isEditing&&!custom){
        const template=ROOM_TEMPLATES.find(t=>name==='room_type'?t.value===value:name==='capacity'&&t.capacity===Number(value))
        if(template){next.room_type=template.value;next.capacity=String(template.capacity)}
      }
      return next
    })
  }

  if (loading && isEditing) {
    return (
      <>
        <div className="flex justify-center items-center h-64">
          <div className="animate-spin rounded-full h-12 w-12 border-b-2 border-blue-600"></div>
        </div>
      </>
    )
  }

  return (
    <>
      <div className="space-y-6">
        {/* Header */}
        <div className="flex flex-wrap items-center gap-4">
          <button
            onClick={() => navigate('/admin/rooms')}
            className="text-gray-600 hover:text-gray-900"
          >
            <FaArrowLeft size={20} />
          </button>
          <div>
            <h1 className="text-3xl font-bold text-gray-900">
              {isEditing ? 'Chỉnh sửa phòng chiếu' : 'Thêm phòng chiếu mới'}
            </h1>
            <p className="text-gray-600">
              {isEditing
                ? 'Cập nhật thông tin phòng chiếu'
                : 'Điền thông tin để tạo phòng chiếu mới'}
            </p>
          </div>
        </div>

        {/* Form */}
        <div className="bg-white rounded-lg shadow-sm">
          <form onSubmit={handleSubmit} className="p-6 space-y-6">
            {error && (
              <div className="bg-red-50 border border-red-200 text-red-700 px-4 py-3 rounded-lg">
                {error}
              </div>
            )}

            {!isEditing&&<label className="flex gap-2 items-center text-sm"><input type="checkbox" checked={custom} onChange={e=>{setCustom(e.target.checked);if(!e.target.checked)setFormData(p=>({...p,capacity:String(ROOM_TEMPLATES.find(t=>t.value===p.room_type).capacity)}))}}/> Cấu hình sức chứa tùy chỉnh (1–500 vị trí)</label>}
            {isEditing&&<p className="text-sm text-gray-600">Ghế thực tế: {existing?.actual_seats??'—'}. Đổi loại phòng hoặc sức chứa sẽ tạo lại toàn bộ ghế. Chỉ thực hiện khi phòng chưa có giao dịch và không còn lịch chiếu hiệu lực.</p>}
            <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
              {/* Room Number */}
              <div>
                <label
                  htmlFor="room_number"
                  className="block text-sm font-medium text-gray-700 mb-2"
                >
                  Số phòng <span className="text-red-500">*</span>
                </label>
                <input
                  type="number"
                  id="room_number"
                  name="room_number"
                  value={formData.room_number}
                  onChange={handleChange}
                  min="1"
                  required
                  className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                  placeholder="Nhập số phòng"
                />
              </div>

              {/* Capacity */}
              <div>
                <label htmlFor="capacity" className="block text-sm font-medium text-gray-700 mb-2">
                  Sức chứa <span className="text-red-500">*</span>
                </label>
                {!isEditing&&!custom?<select id="capacity" name="capacity" value={formData.capacity} onChange={handleChange} className="w-full px-3 py-2 border border-gray-300 rounded-lg">
                  {ROOM_TEMPLATES.map(t=><option key={t.value} value={t.capacity}>{t.capacity} ghế – {t.label}</option>)}
                </select>:<input type="number" id="capacity" name="capacity" min="1" max="500" step="1" required value={formData.capacity} onChange={handleChange} className="w-full px-3 py-2 border border-gray-300 rounded-lg disabled:bg-gray-100"/>}
              </div>

              {/* Room Type */}
              <div>
                <label htmlFor="room_type" className="block text-sm font-medium text-gray-700 mb-2">
                  Loại phòng <span className="text-red-500">*</span>
                </label>
                <select
                  id="room_type"
                  name="room_type"
                 
                  value={formData.room_type}
                  onChange={handleChange}
                  required
                  className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                >
                  {roomTypes.map((type) => (
                    <option key={type.value} value={type.value}>
                      {type.label}
                    </option>
                  ))}
                </select>
              </div>

              {/* Status (only for editing) */}
              {isEditing && (
                <div>
                  <label htmlFor="status" className="block text-sm font-medium text-gray-700 mb-2">
                    Trạng thái
                  </label>
                  <select
                    id="status"
                    name="status"
                    value={formData.status}
                    onChange={handleChange}
                    className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-transparent"
                  >
                    {roomStatuses.map((status) => (
                      <option key={status.value} value={status.value}>
                        {status.label}
                      </option>
                    ))}
                  </select>
                </div>
              )}
            </div>

            {(!isEditing||existing?.room_type!==formData.room_type||existing?.capacity!==Number(formData.capacity))&&<section className="border rounded-xl p-4 space-y-3">
              <h2 className="font-bold">Xem trước sơ đồ ghế tự động</h2>
              <p className="text-sm text-gray-600">Tổng {preview.length} vị trí · {new Set(preview.map(s=>s.row_number)).size} hàng · Ghế thường: {preview.filter(s=>s.seat_type==='REGULAR').length} · VIP: {preview.filter(s=>s.seat_type==='VIP').length} · Đôi: {preview.filter(s=>s.seat_type==='COUPLE').length}</p>
              <p className="text-xs text-gray-600">Mỗi vị trí ghế đôi là một mục đặt vé theo nghiệp vụ hiện tại. Sơ đồ được tạo tự động cùng phòng, không cần thêm từng ghế.</p>
              <SeatGrid seats={preview} interactive={false} colorScheme="admin"/>
            </section>}
            {/* Submit Button */}
            <div className="flex justify-end gap-4 pt-6 border-t">
              <button
                type="button"
                onClick={() => navigate('/admin/rooms')}
                className="px-6 py-2 text-gray-600 border border-gray-300 rounded-lg hover:bg-gray-50"
              >
                Hủy
              </button>
              <button
                type="submit"
                disabled={loading||!preview.length||(isEditing&&!existing)}
                className="px-6 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed flex items-center gap-2"
              >
                {loading ? (
                  <div className="animate-spin rounded-full h-4 w-4 border-b-2 border-white"></div>
                ) : (
                  <FaSave />
                )}
                {isEditing ? 'Cập nhật' : 'Tạo phòng và ghế'}
              </button>
            </div>
          </form>
        </div>
      </div>
    </>
  )
}

export default withOperations('rooms', RoomFormPage)
