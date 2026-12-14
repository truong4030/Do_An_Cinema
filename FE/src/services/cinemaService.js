import apiClient from './apiClient'

const base='/admin/cinemas'
const path=id=>base+'/'+encodeURIComponent(id)
const workspace=id=>base+'/workspaces/'+encodeURIComponent(id)
const roomPath=(id,room)=>workspace(id)+'/rooms/'+encodeURIComponent(room)
export const cinemaService={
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
