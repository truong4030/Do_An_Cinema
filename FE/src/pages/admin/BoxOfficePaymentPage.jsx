import {has} from '../../services/permissionService'
import { useEffect, useState } from 'react'
import { useLocation, useParams, useNavigate } from 'react-router-dom'
import { FaArrowLeft } from 'react-icons/fa'
import ConcessionPicker from '../../components/concession/ConcessionPicker'
import ConcessionReceipt from '../../components/concession/ConcessionReceipt'
import AdminLayout from '../../components/admin/AdminLayout'
import PaymentMethods from '../../components/payment/PaymentMethods'
import { bookingService } from '../../services/bookingService'
import apiClient from '../../services/apiClient'

const BoxOfficePaymentPage = () => {
  const { bookingId } = useParams()
  const navigate = useNavigate()
  const location = useLocation()

  const [booking, setBooking] = useState(null)
  const [cartReady,setCartReady]=useState(false)
  const [payment, setPayment] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [now,setNow]=useState(Date.now())
  useEffect(()=>{const timer=setInterval(()=>setNow(Date.now()),1000);return()=>clearInterval(timer)},[])
  const remaining=booking?Math.max(0,Math.ceil((new Date(booking.created_at).getTime()+300000-now)/1000)):0
  const holdExpired=!!booking&&(booking.status==='CANCELLED'||(booking.status==='PENDING'&&remaining===0))

  useEffect(() => {
    fetchBookingAndPayment().then()
  }, [bookingId])

  const fetchBookingAndPayment = async () => {
    try {
      setLoading(true)

      const bookingResponse = await bookingService.getBookingById(bookingId)
      if (!bookingResponse.data || bookingResponse.code !== 200) {
        setError('Không tìm thấy booking')
        return
      }

      const b=bookingResponse.data
      const expected=location.state?.boxOfficeSale?.showtime?.branch_id
      if(b.booking_type!=='OFFLINE'||!b.branch_id||(expected&&expected!==b.branch_id)){
        setBooking(null);setError('Đơn không thuộc giao dịch bán vé tại chi nhánh đã chọn.');return
      }
      setBooking(b)

      try {
        const existing = await apiClient.get('/payments/booking/'+bookingId)
        if(existing.data?.success && existing.data.data?.id){setPayment(existing.data.data);setCartReady(true)}
      }catch{ /* New booking: select concessions before creating payment. */ }
    } catch (err) {
      console.error('Error fetching booking:', err)
      setError('Có lỗi xảy ra khi tải dữ liệu')
    } finally {
      setLoading(false)
    }
  }

  const finishCart = async order => {
    try {
      setError('')
      if(holdExpired||booking?.status!=='PENDING')throw new Error('Đơn không còn khả năng thanh toán.')
      const result = await bookingService.getBookingById(bookingId)
      if(result.code!==200 || !result.data) throw new Error('Không tìm thấy booking')
      if(result.data.booking_type!=='OFFLINE'||result.data.branch_id!==booking.branch_id||result.data.status!=='PENDING')throw new Error('Đơn hoặc chi nhánh không hợp lệ.')
      setBooking(result.data)
      const response = await apiClient.post('/payments',{booking_id:bookingId,amount:result.data.total_amount})
      if(!response.data?.success || !response.data.data?.id) throw new Error(response.data?.message||'Không tạo được thanh toán')
      setPayment(response.data.data)
      setCartReady(true)
    }catch(e){setError(e.response?.data?.message||e.message)}
  }
  const handleManualConfirm = async (paymentMethod) => {
    if (holdExpired) throw new Error('Đơn đã hết hạn, vui lòng đặt lại.')
    if (!payment) {
      throw new Error('Payment not found')
    }

    const response = await apiClient.patch(`/payments/${payment.id}/confirm`, {
      payment_method: paymentMethod,
    })

    if (!response.data || !response.data.success) {
      throw new Error(response.data?.message || 'Failed to confirm payment')
    }

    return response.data
  }

  const handlePaymentSuccess = async () => {
    try{
      const response=await bookingService.getBookingById(bookingId)
      const confirmed=response.data
      if(response.code!==200||confirmed?.status!=='CONFIRMED'||confirmed.booking_type!=='OFFLINE'||confirmed.branch_id!==booking?.branch_id)throw new Error('Chưa xác nhận được giao dịch đã thanh toán.')
      setBooking(confirmed)
      const sale=location.state?.boxOfficeSale
      if(sale&&sale.showtime?.branch_id===confirmed.branch_id){
        navigate('/admin/box-office',{replace:true,state:{completedBooking:{...sale,booking:confirmed}}})
      }else navigate('/admin/ticket-search?bookingId='+encodeURIComponent(bookingId)+'&branch_id='+encodeURIComponent(confirmed.branch_id))
    }catch(err){setError(err.response?.data?.message||err.message||'Không thể kiểm tra thanh toán. Vui lòng kiểm tra lại, không nhận tiền lần nữa.')}
  }

  if (loading) {
    return (
      <AdminLayout>
        <div className="flex items-center justify-center h-screen bg-gray-50">
          <div className="animate-spin rounded-full h-12 w-12 border-b-2 border-blue-600"></div>
        </div>
      </AdminLayout>
    )
  }

  if (error && !booking) {
    return (
      <AdminLayout>
        <div className="flex items-center justify-center h-screen bg-gray-50">
          <div className="text-center">
            <p className="text-red-600 mb-4">{error}</p>
            <button
              onClick={() => navigate('/admin/box-office')}
              className="bg-red-600 hover:bg-red-700 text-white px-4 py-2 rounded-lg transition-colors duration-300"
            >
              Quay lại
            </button>
          </div>
        </div>
      </AdminLayout>
    )
  }

  return (
    <AdminLayout>
      <div className="min-h-screen bg-gray-50">
        <div className="bg-white shadow-lg border-b border-gray-200">
          <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
            <div className="flex items-center justify-between h-16">
              <button
                onClick={() => navigate('/admin/box-office')}
                className="flex items-center gap-2 text-gray-600 hover:text-gray-900 transition-colors duration-300"
              >
                <FaArrowLeft />
                Quay lại
              </button>
              <h1 className="text-xl font-semibold text-gray-900">Thanh toán vé</h1>
              <div className="w-24"></div>
            </div>
          </div>
        </div>

        <div className="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
          {error&&<p role="alert" className="text-red-600 mb-4">{error}</p>}
          {booking&&booking.status==='PENDING'&&<p className="text-amber-700 text-center mb-4">Thời gian giữ ghế: {String(Math.floor(remaining/60)).padStart(2,'0')}:{String(remaining%60).padStart(2,'0')}</p>}
          {holdExpired&&<p className="text-red-700 text-center mb-4">Đơn đã hết hạn. Không nhận thêm tiền; vui lòng tạo booking mới.</p>}
          {!cartReady && booking && booking.status==='PENDING' && (has('concession_sell')?<ConcessionPicker light bookingId={bookingId} disabled={holdExpired} onSaved={finishCart}/>:<button className="bg-blue-700 text-white rounded px-4 py-2" disabled={holdExpired} onClick={()=>finishCart()}>Tiếp tục thanh toán vé</button>)}
          {cartReady && booking?.status==='PENDING' && <PaymentMethods
            booking={booking}
            isBoxOffice={true}
            holdExpired={holdExpired}
            onManualConfirm={handleManualConfirm}
            onPaymentSuccess={handlePaymentSuccess}
            theme="light"
          />}
          {booking?.status==='CONFIRMED'&&<button className="bg-green-600 text-white px-4 py-2 rounded mb-4" onClick={handlePaymentSuccess}>Xem giao dịch đã thanh toán / In vé</button>}
          {cartReady && <ConcessionReceipt bookingId={bookingId} light />}

          {booking && (
            <div className="mt-8 bg-white rounded-xl shadow-lg p-6 border border-gray-200">
              <h3 className="text-lg font-semibold text-gray-900 mb-4">Thông tin đặt vé</h3>
              <div className="grid grid-cols-2 gap-4 text-sm">
                <div className="col-span-2"><p className="text-gray-600">Chi nhánh</p><p className="text-gray-900 font-semibold">{booking.branch_code} – {booking.branch_name}</p></div>
                <div>
                  <p className="text-gray-600">Mã booking</p>
                  <p className="text-gray-900 font-semibold">{booking.id}</p>
                </div>
                <div>
                  <p className="text-gray-600">Tổng tiền</p>
                  <p className="text-red-600 font-bold">
                    {new Intl.NumberFormat('vi-VN', { style: 'currency', currency: 'VND' }).format(booking.total_amount)}
                  </p>
                </div>
                <div>
                  <p className="text-gray-600">Trạng thái</p>
                  <p className="text-yellow-600 font-semibold capitalize">{booking.status}</p>
                </div>
                <div>
                  <p className="text-gray-600">Loại đặt vé</p>
                  <p className="text-gray-900 font-semibold capitalize">{booking.booking_type}</p>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </AdminLayout>
  )
}

export default BoxOfficePaymentPage
