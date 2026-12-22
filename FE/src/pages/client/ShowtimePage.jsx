import { useEffect, useState } from 'react'
import {
  FaCalendarAlt,
  FaClock,
  FaFilter,
  FaPlay,
  FaSearch,
  FaSpinner,
  FaTicketAlt,
} from 'react-icons/fa'
import { Link, useSearchParams } from 'react-router-dom'
import Header from '../../components/Header'
import { movieService } from '../../services/movieService'
import { cinemaService } from '../../services/cinemaService'
import { errorText } from '../../services/concessionService'

const vnDate = (date = new Date()) => new Date(date.getTime()+7*3600000).toISOString().slice(0,10)

export default function ShowtimePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const [branches, setBranches] = useState([])
  const [branchLoading, setBranchLoading] = useState(true)
  const [branchError, setBranchError] = useState('')
  const [retry, setRetry] = useState(0)
  const requestedBranch = searchParams.get('branch_id')
  const requestedMovie = searchParams.get('movie_id')
  const selectedBranch = requestedBranch || branches[0]?.id || ''
  const branchValid = branches.some(b => b.id === selectedBranch)
  const [showtimes, setShowtimes] = useState([])
  const [movies, setMovies] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)
  const [currentPage, setCurrentPage] = useState(1)
  const [totalPages, setTotalPages] = useState(1)
  const [selectedDate, setSelectedDate] = useState(vnDate())
  const [selectedMovie, setSelectedMovie] = useState(requestedMovie || '')
  const [selectedFormat, setSelectedFormat] = useState('')
  const [searchTerm, setSearchTerm] = useState('')
  const [showFilters, setShowFilters] = useState(false)

  // Get today and next 7 days for date selection
  const getAvailableDates = () => {
    const dates = []
    const today = new Date(vnDate()+'T00:00:00+07:00')
    for (let i = 0; i < 7; i++) {
      const date = new Date(today.getTime()+i*86400000)
      dates.push({
        value: vnDate(date),
        label:
          i === 0
            ? 'Hôm nay'
            : i === 1
              ? 'Ngày mai'
              : date.toLocaleDateString('vi-VN', {
                  weekday: 'short',
                  timeZone: 'Asia/Ho_Chi_Minh',
                  day: '2-digit',
                  month: '2-digit',
                }),
      })
    }
    return dates
  }

  const formatTime = (dateTimeString) => {
    return new Date(dateTimeString).toLocaleTimeString('vi-VN', {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
      timeZone: 'Asia/Ho_Chi_Minh',
    })
  }

  const formatDate = (dateTimeString) => {
    return new Date(dateTimeString).toLocaleDateString('vi-VN',{timeZone:'Asia/Ho_Chi_Minh'})
  }

  const formatPrice = (price) => {
    return new Intl.NumberFormat('vi-VN', {
      style: 'currency',
      currency: 'VND',
    }).format(price)
  }

  const getFormatLabel = (format) => {
    const formatMap = {
      '2D': '2D',
      '3D': '3D',
      'IMAX': 'IMAX',
    }
    return formatMap[format] || format
  }

  const getStatusColor = (status) => {
    const statusColors = {
      'SCHEDULED': 'bg-blue-600',
      'ONGOING': 'bg-green-600',
      'COMPLETED': 'bg-gray-600',
      'CANCELED': 'bg-red-600',
    }
    return statusColors[status] || 'bg-gray-600'
  }

  const getStatusLabel = (status) => {
    const statusLabels = {
      'SCHEDULED': 'Đã lên lịch',
      'ONGOING': 'Đang chiếu',
      'COMPLETED': 'Hoàn thành',
      'CANCELED': 'Đã hủy',
    }
    return statusLabels[status] || status
  }

  useEffect(() => {
    let live = true
    setBranchLoading(true)
    setBranchError('')
    cinemaService.listPublic().then(rows=>{if(live)setBranches(rows||[])})
      .catch(err=>{if(live){setBranches([]);setBranchError(errorText(err))}})
      .finally(()=>{if(live)setBranchLoading(false)})
    return ()=>{live=false}
  },[retry])

  useEffect(() => {
    let live=true
    setShowtimes([])
    setError(null)
    if(branchLoading){setLoading(true);return ()=>{live=false}}
    if(branchError||!branchValid){
      setLoading(false)
      setError(branchError||(requestedBranch?'Chi nhánh chưa mở bán hoặc không tồn tại. Vui lòng chọn rạp khác.':'Chưa có rạp mở bán.'))
      return ()=>{live=false}
    }
    setLoading(true)
    cinemaService.showtimes({
      branch_id:selectedBranch,date:selectedDate,page:currentPage,
      movie_id:selectedMovie,format:selectedFormat,search:searchTerm,
    }).then(data=>{
      if(!live)return
      const pages=Math.max(1,Math.ceil(data.total/data.size))
      setTotalPages(pages)
      if(currentPage>pages){setCurrentPage(pages);return}
      setShowtimes(data.showtimes||[])
    }).catch(err=>{if(live)setError(errorText(err))})
      .finally(()=>{if(live)setLoading(false)})
    return ()=>{live=false}
  },[branchLoading,branchError,branchValid,requestedBranch,selectedBranch,selectedDate,currentPage,selectedMovie,selectedFormat,searchTerm,retry])

  const fetchMovies = async () => {
    try {
      const response = await movieService.getAllMovies()
      if (response.data?.movies) {
        setMovies(response.data.movies)
      }
    } catch (err) {
      console.error('Error fetching movies:', err)
    }
  }

  useEffect(() => {
    fetchMovies()
  }, [])

  useEffect(() => {
    setSelectedMovie(requestedMovie || '')
    setCurrentPage(1)
  }, [requestedMovie])

  useEffect(() => {
    setCurrentPage(1)
  }, [selectedBranch])

  const handleBranchChange = id => {
    setShowtimes([])
    setCurrentPage(1)
    setSearchParams(prev=>{const next=new URLSearchParams(prev);next.set('branch_id',id);return next})
  }

  const handleDateChange = (date) => {
    setSelectedDate(date)
    setCurrentPage(1)
  }

  const handleMovieChange = (movieId) => {
    setSelectedMovie(movieId)
    setCurrentPage(1)
  }

  const handleFormatChange = (format) => {
    setSelectedFormat(format)
    setCurrentPage(1)
  }

  const handleSearch = (term) => {
    setSearchTerm(term)
    setCurrentPage(1)
  }

  const clearFilters = () => {
    setSelectedMovie('')
    setSelectedFormat('')
    setSearchTerm('')
    setCurrentPage(1)
  }

  const getMovieInfo = (movieId) => {
    return movies.find((movie) => movie.id === movieId)
  }

  const availableDates = getAvailableDates()

  return (
    <div className="min-h-screen bg-gradient-to-b from-gray-900 via-black to-gray-900">
      <Header />

      <div className="bg-gradient-to-r from-red-900/20 to-purple-900/20 py-16">
        <div className="max-w-7xl mx-auto px-4">
          <h1 className="text-4xl md:text-5xl font-bold text-white mb-4 flex items-center gap-3">
            <FaCalendarAlt className="text-red-500" />
            Lịch Chiếu Phim
          </h1>
          <p className="text-gray-300 text-lg">Chọn suất chiếu phù hợp với bạn</p>
        </div>
      </div>

      <div className="max-w-7xl mx-auto px-4 py-8">
        <section className="mb-8 bg-gray-900/80 border border-gray-800 rounded-2xl p-5">
          <label className="block text-xl font-semibold text-white mb-3" htmlFor="cinema-branch">Chọn rạp chiếu</label>
          <select id="cinema-branch" className="w-full max-w-xl bg-gray-800 border border-gray-600 text-white px-3 py-2 rounded-lg" value={branchValid?selectedBranch:''} disabled={branchLoading||!branches.length} onChange={e=>handleBranchChange(e.target.value)}>
            <option value="" disabled>{branchLoading?'Đang tải rạp…':'Chọn chi nhánh đang mở bán'}</option>
            {branches.map(b=><option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}
          </select>
          <p className="text-sm text-gray-400 mt-2">Chỉ hiển thị suất chiếu của rạp đã chọn.</p>
        </section>
        {/* Date Selection */}
        <div className="mb-8 bg-gray-900/80 border border-gray-800 rounded-2xl p-5 shadow-xl">
          <h2 className="text-xl font-semibold text-white mb-4 flex items-center">
            <FaCalendarAlt className="mr-2 text-red-600" />
            Chọn ngày
          </h2>
          <div className="flex space-x-2 overflow-x-auto pb-2">
            {availableDates.map((date) => (
              <button
                key={date.value}
                onClick={() => handleDateChange(date.value)}
                className={`px-4 py-2 rounded-lg font-medium whitespace-nowrap transition-all duration-300 ${
                  selectedDate === date.value
                    ? 'bg-red-600 text-white'
                    : 'bg-gray-800 text-gray-300 hover:bg-gray-700'
                }`}
              >
                {date.label}
              </button>
            ))}
          </div>
        </div>

        {/* Filters */}
        <div className="mb-8 bg-gray-900/80 border border-gray-800 rounded-2xl p-5 shadow-xl">
          <div className="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-4 mb-4">
            <h2 className="text-xl font-semibold text-white flex items-center">
              <FaFilter className="mr-2 text-red-600" />
              Bộ lọc
            </h2>
            <button
              onClick={() => setShowFilters(!showFilters)}
              className="lg:hidden bg-gray-800 text-white px-4 py-2 rounded-lg hover:bg-gray-700 transition-colors duration-300"
            >
              {showFilters ? 'Ẩn bộ lọc' : 'Hiện bộ lọc'}
            </button>
          </div>

          <div className={`${showFilters ? 'block' : 'hidden'} lg:block`}>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-4 mb-4">
              {/* Search */}
              <div className="relative">
                <FaSearch className="absolute left-3 top-3 text-gray-400" />
                <input
                  type="text"
                  placeholder="Tìm kiếm phim..."
                  value={searchTerm}
                  onChange={(e) => handleSearch(e.target.value)}
                  className="w-full bg-gray-800 border border-gray-600 text-white pl-10 pr-4 py-2 rounded-lg focus:outline-none focus:border-red-600"
                />
              </div>

              {/* Movie Filter */}
              <select
                value={selectedMovie}
                onChange={(e) => handleMovieChange(e.target.value)}
                className="w-full bg-gray-800 border border-gray-600 text-white px-3 py-2 rounded-lg focus:outline-none focus:border-red-600"
              >
                <option value="">Tất cả phim</option>
                {movies.map((movie) => (
                  <option key={movie.id} value={movie.id}>
                    {movie.title}
                  </option>
                ))}
              </select>

              {/* Format Filter */}
              <select
                value={selectedFormat}
                onChange={(e) => handleFormatChange(e.target.value)}
                className="w-full bg-gray-800 border border-gray-600 text-white px-3 py-2 rounded-lg focus:outline-none focus:border-red-600"
              >
                <option value="">Tất cả định dạng</option>
                <option value="2D">2D</option>
                <option value="3D">3D</option>
                <option value="IMAX">IMAX</option>
              </select>
            </div>

            {/* Clear Filters */}
            {(selectedMovie || selectedFormat || searchTerm) && (
              <button
                onClick={clearFilters}
                className="text-red-400 hover:text-red-300 font-medium transition-colors duration-300"
              >
                Xóa bộ lọc
              </button>
            )}
          </div>
        </div>

        {/* Loading State */}
        {loading && (
          <div className="flex justify-center items-center py-12">
            <FaSpinner className="animate-spin text-4xl text-red-600" />
          </div>
        )}

        {/* Error State */}
        {error && (
          <div className="text-center py-12">
            <p className="text-red-400 text-lg mb-4">{error}</p>
            <button
              onClick={()=>setRetry(n=>n+1)}
              className="bg-red-600 hover:bg-red-700 text-white px-6 py-2 rounded-lg transition-colors duration-300"
            >
              Thử lại
            </button>
          </div>
        )}

        {/* Showtimes Grid */}
        {!loading && !error && (
          <>
            {showtimes.length === 0 ? (
              <div className="text-center py-12">
                <p className="text-gray-400 text-lg">Không có suất chiếu nào trong ngày này.</p>
              </div>
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6 mb-8">
                {showtimes.map((showtime) => {
                  const movie = getMovieInfo(showtime.movie_id) || {title:showtime.movie_title,poster_url:showtime.poster_url}
                  return (
                    <div
                      key={showtime.id}
                      className="bg-gray-900 border border-gray-800 rounded-xl overflow-hidden shadow-lg hover:border-red-600/70 hover:-translate-y-1 transition-all duration-300"
                    >
                      {/* Movie Poster & Info */}
                      <div className="relative">
                        {movie?.poster_url ? (
                          <img
                            src={movie.poster_url}
                            alt={movie.title || 'Movie'}
                            className="w-full h-48 object-cover"
                          />
                        ) : (
                          <div className="w-full h-48 bg-gray-800 flex items-center justify-center">
                            <div className="text-center text-gray-400">
                              <div className="text-4xl mb-2">🎬</div>
                              <div className="text-sm">Không có poster</div>
                            </div>
                          </div>
                        )}
                        <div className="absolute top-2 right-2 flex space-x-2">
                          <span
                            className={`px-2 py-1 rounded-full text-xs font-medium text-white ${getStatusColor(showtime.status)}`}
                          >
                            {getStatusLabel(showtime.status)}
                          </span>
                          <span className="bg-black/70 text-white px-2 py-1 rounded-full text-xs font-medium">
                            {getFormatLabel(showtime.format)}
                          </span>
                        </div>
                        <div className="absolute inset-0 bg-gradient-to-t from-black/60 to-transparent"></div>
                      </div>

                      {/* Showtime Details */}
                      <div className="p-6">
                        <h3 className="text-xl font-semibold text-white mb-2 line-clamp-1">
                          {movie?.title || 'Unknown Movie'}
                        </h3>

                        <div className="space-y-3 mb-4">
                          <p className="text-sm text-gray-300">{showtime.branch_name} · Phòng {showtime.room_number}</p>
                          {/* Time & Date */}
                          <div className="flex items-center text-gray-300">
                            <FaClock className="mr-2 text-red-600" />
                            <span>
                              {formatTime(showtime.start_time)} - {formatTime(showtime.end_time)}
                            </span>
                          </div>

                          {/* Date */}
                          <div className="flex items-center text-gray-300">
                            <FaCalendarAlt className="mr-2 text-red-600" />
                            <span>{formatDate(showtime.start_time)}</span>
                          </div>

                          {/* Price */}
                          <div className="flex items-center justify-between">
                            <span className="text-gray-400">Giá vé từ:</span>
                            <span className="text-red-400 font-semibold text-lg">
                              {formatPrice(showtime.base_price)}
                            </span>
                          </div>
                        </div>

                        {/* Actions */}
                        <div className="flex space-x-2">
                          <Link
                            to={`/showtimes/${showtime.id}/booking?branch_id=${encodeURIComponent(showtime.branch_id)}`}
                            className="flex-1 bg-red-600 hover:bg-red-700 text-white px-4 py-2 rounded-lg font-medium transition-colors duration-300 flex items-center justify-center space-x-2"
                          >
                            <FaTicketAlt />
                            <span>Đặt vé</span>
                          </Link>
                          {movie?.trailer_url && (
                            <a
                              href={movie.trailer_url}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="bg-gray-700 hover:bg-gray-600 text-white p-2 rounded-lg transition-colors duration-300"
                            >
                              <FaPlay />
                            </a>
                          )}
                        </div>
                      </div>
                    </div>
                  )
                })}
              </div>
            )}

            {/* Pagination */}
            {totalPages > 1 && (
              <div className="flex justify-center items-center space-x-2">
                <button
                  onClick={() => setCurrentPage((prev) => Math.max(prev - 1, 1))}
                  disabled={currentPage === 1}
                  className="px-4 py-2 bg-gray-800 text-white rounded-lg hover:bg-gray-700 disabled:opacity-50 disabled:cursor-not-allowed transition-colors duration-300"
                >
                  Trước
                </button>

                <div className="flex space-x-1">
                  {[...Array(Math.min(5, totalPages))].map((_, i) => {
                    const pageNum = Math.max(1, currentPage - 2) + i
                    if (pageNum > totalPages) return null

                    return (
                      <button
                        key={pageNum}
                        onClick={() => setCurrentPage(pageNum)}
                        className={`px-3 py-2 rounded-lg font-medium transition-colors duration-300 ${
                          currentPage === pageNum
                            ? 'bg-red-600 text-white'
                            : 'bg-gray-800 text-gray-300 hover:bg-gray-700'
                        }`}
                      >
                        {pageNum}
                      </button>
                    )
                  })}
                </div>

                <button
                  onClick={() => setCurrentPage((prev) => Math.min(prev + 1, totalPages))}
                  disabled={currentPage === totalPages}
                  className="px-4 py-2 bg-gray-800 text-white rounded-lg hover:bg-gray-700 disabled:opacity-50 disabled:cursor-not-allowed transition-colors duration-300"
                >
                  Sau
                </button>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  )
}
