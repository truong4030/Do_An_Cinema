import apiClient from './apiClient'
import { roomService as rooms } from './roomApi'
import { seatService as seats } from './seatApi'
import { showtimeService as shows } from './showtimeApi'

export const operationMessage = error =>
  error.response?.data?.message || error.message || 'Không thể xử lý yêu cầu'

export const branchPath = (path, id) => {
  const [base, query] = path.split('?')
  const params = new URLSearchParams(query)
  params.set('branch_id', id)
  return base + '?' + params
}

export const vietnamTime = value =>
  new Date(new Date(value).getTime() + 7 * 3600000).toISOString().slice(0, 16)

export const inVietnam = value => new Date(value + ':00+07:00')

// Bind the branch at render time. Never read a mutable "current branch" in
// the middle of a save or fall back to the legacy mutation endpoints.
export function operationsFor(branch) {
  if (!branch) throw new Error('Chưa chọn chi nhánh')
  const root = '/admin/cinemas/operations/' + encodeURIComponent(branch)
  const send = async (method, path, data, params) => {
    const response = await apiClient({method, url:root + path, data, params})
    return {success:true, data:response.data.data}
  }
  const get = (path, params) => send('get', path, undefined, params)
  const item = (kind, id) => '/' + kind + '/' + encodeURIComponent(id)
  const listAll = async (path, params) => {
    const first = await get(path, {...params, page:1, size:1000})
    for(let page=2; page<=first.data.paging.total_pages; page++) {
      const next = await get(path, {...params, page, size:1000})
      first.data.data.push(...next.data.data)
    }
    return first
  }
  const roomService = {
    getRoomTypes: rooms.getRoomTypes,
    getRoomStatuses: rooms.getRoomStatuses,
    getRooms: (page, size, search, room_type, status) =>
      get('/rooms',{page,size,search,room_type,status}),
    allRooms: () => listAll('/rooms'),
    getRoomById: id => get(item('rooms',id)),
    createRoom: data => send('post','/rooms',data),
    updateRoom: (id,data) => send('put',item('rooms',id),data),
    deleteRoom: id => send('delete',item('rooms',id)),
    initializeSeats: id => send('post',item('rooms',id)+'/initialize'),
    syncCapacity: id => send('post',item('rooms',id)+'/sync')
  }
  const seatService = {
    getSeatTypes: seats.getSeatTypes,
    getSeatStatuses: () => seats.getSeatStatuses().filter(s => s.value!=='OCCUPIED'),
    getSeats: (page,size,search,room_id,seat_type,status,row) =>
      get('/seats',{page,size,search,room_id,seat_type,status,row}),
    getSeatsByRoom: room_id => listAll('/seats',{room_id}),
    getSeatById: id => get(item('seats',id)),
    createSeat: data => send('post','/seats',data),
    updateSeat: (id,data) => send('put',item('seats',id),data),
    updateSeatStatus: (id,status) => send('patch',item('seats',id)+'/status',{status}),
    deleteSeat: id => send('delete',item('seats',id))
  }
  const showtimeService = {
    getShowtimeFormats: shows.getShowtimeFormats,
    getShowtimeStatuses: shows.getShowtimeStatuses,
    options: async () => (await get('/showtimes/options')).data,
    getShowtimes: async (page,size,search,movie_id,room_id,format,status,from,to) => {
      const params={page,size,search,movie_id,room_id,format,status,from,to}
      const res = size===1000 ? await listAll('/showtimes',params) : await get('/showtimes',params)
      res.data.data = res.data.data.map(st => ({
        ...st, duration:st.duration+' phút',
        room:{id:st.room_id,room_number:st.room_number},
        movie:{id:st.movie_id,title:st.movie_title,duration:st.duration}
      }))
      return res
    },
    getShowtimeById: async id => (await get(item('showtimes',id))).data,
    createShowtime: data => send('post','/showtimes',data),
    updateShowtime: (id,data) => send('put',item('showtimes',id),data),
    cancel: id => send('delete',item('showtimes',id))
  }
  return {roomService,seatService,showtimeService}
}
