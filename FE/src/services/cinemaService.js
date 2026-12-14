import apiClient from './apiClient'

const base='/admin/cinemas'
const path=id=>base+'/'+encodeURIComponent(id)
const workspace=id=>base+'/workspaces/'+encodeURIComponent(id)
const pos=id=>base+'/pos/'+encodeURIComponent(id)
const posShowtime=(id,showtime)=>pos(id)+'/showtimes/'+encodeURIComponent(showtime)
const roomPath=(id,room)=>workspace(id)+'/rooms/'+encodeURIComponent(room)
export const cinemaService={
 activation:async id=> (await apiClient.get(workspace(id)+'/activation')).data.data,
 activate:async(id,code)=> (await apiClient.post(workspace(id)+'/activation',{code})).data.data,
 createOperationalShowtime:async(id,data)=> (await apiClient.post(workspace(id)+'/operational/showtimes',data)).data.data,
 cancelOperationalShowtime:async(id,showtime)=> (await apiClient.delete(workspace(id)+'/operational/showtimes/'+encodeURIComponent(showtime))).data.data,
 operationalSeatStatus:async(id,room,seat,status)=> (await apiClient.patch(workspace(id)+'/operational/rooms/'+encodeURIComponent(room)+'/seats/'+encodeURIComponent(seat),{status})).data.data,
 ticketBranches:async signal=> (await apiClient.get(base+'/tickets/branches',{signal})).data.data,
 ticketShowtimes:async(id,page,signal)=> (await apiClient.get(base+'/tickets/'+encodeURIComponent(id)+'/showtimes',{params:{page},signal})).data.data,
 posBranches:async signal=> (await apiClient.get(base+'/pos/branches',{signal})).data.data,
 posShowtimes:async(id,page,signal)=> (await apiClient.get(pos(id)+'/showtimes',{params:{page},signal})).data.data,
 posBookingDetail:async(id,showtime,signal)=> (await apiClient.get(posShowtime(id,showtime)+'/booking',{signal})).data.data,
 posAvailability:async(id,showtime,signal)=> (await apiClient.get(posShowtime(id,showtime)+'/availability',{signal})).data.data,
 preparation:async id=> (await apiClient.get(workspace(id)+'/preparation')).data.data,
 prepare:async id=> (await apiClient.post(workspace(id)+'/preparation')).data.data,
 promote:async id=> (await apiClient.post(workspace(id)+'/preparation/promote')).data.data,
 reopen:async id=> (await apiClient.post(workspace(id)+'/preparation/reopen')).data.data,
 showtimes:async params=> (await apiClient.get('/cinemas/showtimes',{params})).data.data,
 bookingDetail:async(id,branchId,signal)=> (await apiClient.get('/cinemas/showtimes/'+encodeURIComponent(id)+'/booking',{params:branchId?{branch_id:branchId}:{},signal})).data.data,
 availability:async(id,branchId,signal)=> (await apiClient.get('/cinemas/showtimes/'+encodeURIComponent(id)+'/availability',{params:branchId?{branch_id:branchId}:{},signal})).data.data,
 inventory:async id=> (await apiClient.get(workspace(id)+'/inventory')).data.data,
 saveInventory:async(id,product,data)=> (await apiClient.put(workspace(id)+'/inventory/'+encodeURIComponent(product),data)).data.data,
 workspaces:async()=> (await apiClient.get(base+'/workspaces')).data.data,
 workspace:async id=> (await apiClient.get(workspace(id))).data.data,
 createRoom:async(id,data)=> (await apiClient.post(workspace(id)+'/rooms',data)).data.data,
 seats:async(id,room)=> (await apiClient.get(roomPath(id,room)+'/seats')).data.data,
 seatStatus:async(id,room,seat,status)=> (await apiClient.patch(roomPath(id,room)+'/seats/'+encodeURIComponent(seat),{status})).data.data,
 createShowtime:async(id,data)=> (await apiClient.post(workspace(id)+'/showtimes',data)).data.data,
 removeShowtime:async(id,showtime)=> (await apiClient.delete(workspace(id)+'/showtimes/'+encodeURIComponent(showtime))).data.data,
 listPublic:async()=> (await apiClient.get('/cinemas')).data.data,
 list:async()=> (await apiClient.get(base)).data.data,
 detail:async id=> (await apiClient.get(path(id))).data.data,
 create:async data=> (await apiClient.post(base,data)).data.data,
 update:async(id,data)=> (await apiClient.put(path(id),data)).data.data,
 savePlan:async(id,data)=> (await apiClient.put(path(id)+'/room-plans',data)).data.data,
 removePlan:async(id,number)=> (await apiClient.delete(path(id)+'/room-plans/'+encodeURIComponent(number))).data.data,
 assign:async(id,user,add)=> (await (add?apiClient.put(path(id)+'/staff/'+encodeURIComponent(user)):apiClient.delete(path(id)+'/staff/'+encodeURIComponent(user)))).data.data
}
