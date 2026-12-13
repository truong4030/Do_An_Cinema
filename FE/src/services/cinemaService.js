import apiClient from './apiClient'

const base='/admin/cinemas'
const path=id=>base+'/'+encodeURIComponent(id)
export const cinemaService={
 listPublic:async()=> (await apiClient.get('/cinemas')).data.data,
 list:async()=> (await apiClient.get(base)).data.data,
 detail:async id=> (await apiClient.get(path(id))).data.data,
 create:async data=> (await apiClient.post(base,data)).data.data,
 update:async(id,data)=> (await apiClient.put(path(id),data)).data.data,
 savePlan:async(id,data)=> (await apiClient.put(path(id)+'/room-plans',data)).data.data,
 removePlan:async(id,number)=> (await apiClient.delete(path(id)+'/room-plans/'+encodeURIComponent(number))).data.data,
 assign:async(id,user,add)=> (await (add?apiClient.put(path(id)+'/staff/'+encodeURIComponent(user)):apiClient.delete(path(id)+'/staff/'+encodeURIComponent(user)))).data.data
}
