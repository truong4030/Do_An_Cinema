import { useEffect, useState } from 'react'
import { FaCalendarAlt, FaClock, FaEdit, FaPlus, FaSearch, FaTrash, FaTable, FaStream } from 'react-icons/fa'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { withOperations } from '../../components/admin/OperationScope'
import { operationMessage } from '../../services/cinemaOperations'
import Card from '../../components/common/Card'
import Button from '../../components/common/Button'
import LoadingSpinner from '../../components/common/LoadingSpinner'
import ShowtimeTimelineView from '../../components/admin/ShowtimeTimelineView'
import { vietnamTime } from '../../services/cinemaOperations'
const formatDateTime = value => new Date(value).toLocaleString('vi-VN',{timeZone:'Asia/Ho_Chi_Minh',dateStyle:'medium',timeStyle:'short'})

const ShowtimesPage = ({ showtimeService, scoped, branch }) => {
  const go = useNavigate()
  const navigate = path => go(scoped(path))
  const [searchParams] = useSearchParams()
  const [showtimes, setShowtimes] = useState([])
  const [rooms, setRooms] = useState([])
  const [movies, setMovies] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [currentPage, setCurrentPage] = useState(1)
  const [totalPages, setTotalPages] = useState(1)
  const [search, setSearch] = useState('')
  const [selectedRoom, setSelectedRoom] = useState('')
  const [selectedMovie, setSelectedMovie] = useState('')
  const [selectedFormat, setSelectedFormat] = useState('')
  const [selectedStatus, setSelectedStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [viewMode, setViewMode] = useState(() => searchParams.get('view') || 'table')
  const [timelineDate, setTimelineDate] = useState(() => searchParams.get('date') || vietnamTime(Date.now()).slice(0,10))

  const showtimeFormats = showtimeService.getShowtimeFormats()
  const showtimeStatuses = showtimeService.getShowtimeStatuses()

  const fetchShowtimes = async () => {
    try {
      setError('')
      setLoading(true)

      const pageSize = viewMode === 'timeline' ? 1000 : 10

      let useDateFrom = dateFrom
      let useDateTo = dateTo

      if (viewMode === 'timeline') {
        useDateFrom = timelineDate
        useDateTo = timelineDate
      }

      const response = await showtimeService.getShowtimes(
        currentPage,
        pageSize,
        search,
        selectedMovie,
        selectedRoom,
        selectedFormat,
        selectedStatus,
        useDateFrom,
        useDateTo,
      )

      if (response.success) {
        const showtimesData = response.data.data || []
        setShowtimes(showtimesData)
        setTotalPages(response.data.paging?.total_pages || 1)

      } else {
        setError('Không thể tải danh sách lịch chiếu')
      }
    } catch (err) {
      setError(operationMessage(err))
      console.error('Error fetching showtimes:', err)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchShowtimes().then()
  }, [
    currentPage,
    search,
    selectedMovie,
    selectedRoom,
    selectedFormat,
    selectedStatus,
    dateFrom,
    dateTo,
    viewMode,
    timelineDate,
  ])

  useEffect(() => {
    let live=true
    showtimeService.options().then(options=>{
      if(live){setRooms(options.rooms);setMovies(options.movies)}
    }).catch(err=>{if(live)setError(operationMessage(err))})
    return ()=>{live=false}
  }, [showtimeService])

  const handleDateChange = (newDate) => {
    setTimelineDate(newDate)
  }

  const handleSearch = (e) => {
    setSearch(e.target.value)
    setCurrentPage(1)
  }

  const handleDelete = async (id) => {
    if (!window.confirm(`${branch.code} · Hủy suất chiếu này? Lịch sử sẽ được giữ lại.`)) {
      return
    }

    try {
      await showtimeService.cancel(id)
      fetchShowtimes().then()
    } catch (err) {
      alert(operationMessage(err))
      console.error('Error deleting showtime:', err)
    }
  }

  const getStatusColor = (status) => {
    switch (status) {
      case 'SCHEDULED':
        return 'bg-blue-100 text-blue-800'
      case 'ONGOING':
        return 'bg-green-100 text-green-800'
      case 'COMPLETED':
        return 'bg-gray-100 text-gray-800'
      case 'CANCELED':
        return 'bg-red-100 text-red-800'
      default:
        return 'bg-gray-100 text-gray-800'
    }
  }

  const getFormatLabel = (format) => {
    const formatObj = showtimeFormats.find((f) => f.value === format)
    return formatObj ? formatObj.label : format
  }

  const getRoomName = (showtime) => {
    return showtime.room ? `Phòng ${showtime.room.room_number}` : showtime.room_id
  }

  const getMovieName = (showtime) => {
    return showtime.movie ? showtime.movie.title : showtime.movie_id
  }

  const handleCreateFromTimeline = (roomId, startTime) => {
    const dateTimeStr = vietnamTime(startTime)
    navigate(`/admin/showtimes/new?roomId=${roomId}&startTime=${encodeURIComponent(dateTimeStr)}`)
  }

  return (
    <>
      <div className="space-y-6">
        <Card>
          <div className="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-4">
            <div>
              <h1 className="text-3xl font-bold text-gray-900 mb-2">Quản lý Lịch chiếu</h1>
              <p className="text-gray-600">Quản lý lịch chiếu phim</p>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <div className="flex bg-gray-100 rounded-lg p-1">
                <button
                  onClick={() => setViewMode('table')}
                  className={`flex items-center gap-2 px-4 py-2 rounded-md transition-colors ${
                    viewMode === 'table'
                      ? 'bg-white text-blue-600 shadow-sm'
                      : 'text-gray-600 hover:text-gray-900'
                  }`}
                >
                  <FaTable />
                  <span>Bảng</span>
                </button>
                <button
                  onClick={() => { setViewMode('timeline'); setSelectedStatus(''); setCurrentPage(1) }}
                  className={`flex items-center gap-2 px-4 py-2 rounded-md transition-colors ${
                    viewMode === 'timeline'
                      ? 'bg-white text-blue-600 shadow-sm'
                      : 'text-gray-600 hover:text-gray-900'
                  }`}
                >
                  <FaStream />
                  <span>Timeline</span>
                </button>
              </div>
              <Link to={scoped('/admin/showtimes/new')}>
                <Button>
                  <FaPlus />
                  <span>Thêm mới</span>
                </Button>
              </Link>
            </div>
          </div>
        </Card>

        {viewMode === 'timeline' && (
          <Card>
            <div className="flex flex-wrap items-center gap-4">
              <div className="flex-1">
                <label className="block text-sm font-medium text-gray-700 mb-2">
                  Chọn ngày xem timeline
                </label>
                <div className="relative">
                  <FaCalendarAlt className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                  <input
                    type="date"
                    value={timelineDate}
                    onChange={(e) => setTimelineDate(e.target.value)}
                    className="w-full pl-10 pr-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
                  />
                </div>
              </div>
            </div>
          </Card>
        )}

        {viewMode === 'table' && (
          <Card>
          <div className="grid grid-cols-1 md:grid-cols-4 gap-4 mb-4">
            <div className="relative">
              <FaSearch className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
              <input
                type="text"
                placeholder="Tìm kiếm lịch chiếu..."
                value={search}
                onChange={handleSearch}
                className="w-full pl-10 pr-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
              />
            </div>

            <select
              value={selectedMovie}
              onChange={(e) => {
                setSelectedMovie(e.target.value)
                setCurrentPage(1)
              }}
              className="px-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
            >
              <option value="">Tất cả phim</option>
              {movies.map((movie) => (
                <option key={movie.id} value={movie.id}>
                  {movie.title}
                </option>
              ))}
            </select>

            <select
              value={selectedRoom}
              onChange={(e) => {
                setSelectedRoom(e.target.value)
                setCurrentPage(1)
              }}
              className="px-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
            >
              <option value="">Tất cả phòng</option>
              {rooms.map((room) => (
                <option key={room.id} value={room.id}>
                  Phòng {room.room_number}
                </option>
              ))}
            </select>

            <select
              value={selectedFormat}
              onChange={(e) => {
                setSelectedFormat(e.target.value)
                setCurrentPage(1)
              }}
              className="px-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
            >
              <option value="">Tất cả định dạng</option>
              {showtimeFormats.map((format) => (
                <option key={format.value} value={format.value}>
                  {format.label}
                </option>
              ))}
            </select>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
            <select
              value={selectedStatus}
              onChange={(e) => {
                setSelectedStatus(e.target.value)
                setCurrentPage(1)
              }}
              className="px-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
            >
              <option value="">Tất cả trạng thái</option>
              {showtimeStatuses.map((status) => (
                <option key={status.value} value={status.value}>
                  {status.label}
                </option>
              ))}
            </select>

            <div className="relative">
              <FaCalendarAlt className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
              <input
                type="date"
                value={dateFrom}
                onChange={(e) => {
                  setDateFrom(e.target.value)
                  setCurrentPage(1)
                }}
                className="w-full pl-10 pr-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
                placeholder="Từ ngày"
              />
            </div>

            <div className="relative">
              <FaCalendarAlt className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
              <input
                type="date"
                value={dateTo}
                onChange={(e) => {
                  setDateTo(e.target.value)
                  setCurrentPage(1)
                }}
                className="w-full pl-10 pr-4 py-3 border border-gray-300 rounded-lg focus:ring-2 focus:ring-blue-500 focus:border-blue-500 transition-all duration-200 outline-none"
                placeholder="Đến ngày"
              />
            </div>

            <Button
              variant="secondary"
              onClick={() => {
                setSearch('')
                setSelectedMovie('')
                setSelectedRoom('')
                setSelectedFormat('')
                setSelectedStatus('')
                setDateFrom('')
                setDateTo('')
                setCurrentPage(1)
              }}
            >
              Xóa bộ lọc
            </Button>
          </div>
        </Card>
        )}

        {loading ? (
          <LoadingSpinner size="lg" text="Đang tải danh sách lịch chiếu..." />
        ) : error ? (
          <div className="bg-red-50 border-l-4 border-red-500 p-4 rounded-lg">
            <div className="flex items-start">
              <span className="text-red-500 text-xl mr-3">⚠</span>
              <div>
                <h3 className="text-sm font-semibold text-red-800">Lỗi tải dữ liệu</h3>
                <p className="text-sm text-red-700 mt-1">{error}</p>
              </div>
            </div>
          </div>
        ) : viewMode === 'timeline' ? (
          <ShowtimeTimelineView scoped={scoped}
            showtimes={showtimes}
            rooms={rooms.filter(r=>r.status==="ACTIVE"&&(!selectedRoom||r.id===selectedRoom))}
            selectedDate={timelineDate}
            onCreateShowtime={handleCreateFromTimeline}
            onDateChange={handleDateChange}
          />
        ) : (
          <>
            <Card padding="none">
              <div className="overflow-x-auto">
                <table className="min-w-full divide-y divide-gray-200">
                <thead className="bg-gray-50">
                  <tr>
                    <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Phim
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Phòng
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Thời gian
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Định dạng
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Giá vé
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Trạng thái
                    </th>
                    <th className="px-6 py-3 text-right text-xs font-medium text-gray-500 uppercase tracking-wider">
                      Thao tác
                    </th>
                  </tr>
                </thead>
                <tbody className="bg-white divide-y divide-gray-200">
                  {showtimes.map((showtime) => (
                    <tr
                      key={showtime.id}
                      className={`hover:bg-gray-50 ${showtime.editable ? 'bg-blue-50' : ''}`}
                    >
                      <td className="px-6 py-4">
                        <div className="text-sm font-medium text-gray-900">
                          {getMovieName(showtime)}
                        </div>
                      </td>
                      <td className="px-6 py-4 whitespace-nowrap">
                        <div className="text-sm text-gray-900">{getRoomName(showtime)}</div>
                      </td>
                      <td className="px-6 py-4">
                        <div className="text-sm text-gray-900">
                          <div className="flex items-center gap-1">
                            <FaClock className="text-gray-400" />
                            {formatDateTime(showtime.start_time)}
                          </div>
                          <div className="text-xs text-gray-500 mt-1">
                            Kết thúc: {formatDateTime(showtime.end_time)}
                          </div>
                          <div className="text-xs text-blue-600 mt-1">
                            Thời lượng: {showtime.duration}
                          </div>
                        </div>
                      </td>
                      <td className="px-6 py-4 whitespace-nowrap">
                        <div className="text-sm text-gray-900">
                          {getFormatLabel(showtime.format)}
                        </div>
                      </td>
                      <td className="px-6 py-4 whitespace-nowrap">
                        <div className="text-sm font-medium text-gray-900">
                          {showtime.base_price.toLocaleString('vi-VN')} VNĐ
                        </div>
                      </td>
                      <td className="px-6 py-4 whitespace-nowrap">
                        <span className={`text-xs px-3 py-1 rounded-full ${getStatusColor(showtime.status)}`}>
                          {showtimeStatuses.find(s=>s.value===showtime.status)?.label||showtime.status}
                        </span>
                      </td>
                      <td className="px-6 py-4 whitespace-nowrap text-right text-sm font-medium">
                        {showtime.editable?<div className="flex items-center justify-end gap-2">
                          <Link
                            to={scoped(`/admin/showtimes/${showtime.id}/edit`)}
                            className="text-indigo-600 hover:text-indigo-900"
                            title="Chỉnh sửa"
                          >
                            <FaEdit />
                          </Link>
                          <button
                            onClick={() => handleDelete(showtime.id)}
                            className="text-red-600 hover:text-red-900"
                            title="Hủy suất chiếu"
                          >
                            <FaTrash />
                          </button>
                        </div>:<span className="text-xs text-gray-500">Chỉ xem</span>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>

              {showtimes.length === 0 && (
                <div className="text-center py-12">
                  <div className="w-16 h-16 bg-gray-100 rounded-full flex items-center justify-center mx-auto mb-4">
                    <span className="text-3xl">🎬</span>
                  </div>
                  <h3 className="text-lg font-semibold text-gray-900 mb-2">Chưa có lịch chiếu nào</h3>
                  <p className="text-gray-500">Hãy thêm lịch chiếu đầu tiên vào hệ thống</p>
                </div>
              )}
              </div>
            </Card>

            {totalPages > 1 && (
              <Card>
                <div className="flex justify-center overflow-x-auto">
                  <nav className="flex space-x-2 px-2">
                    <button
                      onClick={() => setCurrentPage((prev) => Math.max(prev - 1, 1))}
                      disabled={currentPage === 1}
                      className="px-4 py-2 border border-gray-300 rounded-lg hover:bg-gray-50 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
                    >
                      ← Trước
                    </button>

                  {(() => {
                    const delta = 2
                    const range = []
                    const rangeWithDots = []

                    for (
                      let i = Math.max(2, currentPage - delta);
                      i <= Math.min(totalPages - 1, currentPage + delta);
                      i++
                    ) {
                      range.push(i)
                    }

                    if (currentPage - delta > 2) {
                      rangeWithDots.push(1, '...')
                    } else {
                      rangeWithDots.push(1)
                    }

                    rangeWithDots.push(...range.filter((page) => page !== 1))

                    if (currentPage + delta < totalPages - 1) {
                      rangeWithDots.push('...', totalPages)
                    } else if (totalPages > 1 && !rangeWithDots.includes(totalPages)) {
                      rangeWithDots.push(totalPages)
                    }

                    return rangeWithDots.map((page, index) => {
                      if (page === '...') {
                        return (
                          <span key={`dots-${index}`} className="px-3 py-2 text-sm text-gray-500">
                            ...
                          </span>
                        )
                      }

                      return (
                        <button
                          key={page}
                          onClick={() => setCurrentPage(page)}
                          className={`px-3 py-2 text-sm rounded-lg transition-colors ${
                            currentPage === page
                              ? 'bg-blue-600 text-white font-semibold'
                              : 'text-gray-600 hover:bg-gray-100'
                          }`}
                        >
                          {page}
                        </button>
                      )
                    })
                  })()}

                    <button
                      onClick={() => setCurrentPage((prev) => Math.min(prev + 1, totalPages))}
                      disabled={currentPage === totalPages}
                      className="px-4 py-2 border border-gray-300 rounded-lg hover:bg-gray-50 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
                    >
                      Sau →
                    </button>
                  </nav>
                </div>
              </Card>
            )}
          </>
        )}
      </div>
    </>
  )
}

export default withOperations('showtimes', ShowtimesPage)
