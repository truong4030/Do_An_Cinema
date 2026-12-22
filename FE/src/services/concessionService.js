import apiClient from './apiClient'
const get = async path => (await apiClient.get('/concessions'+path)).data.data
const admin = '/admin/concessions'
export const concessionService = {
 staffBooking: async (id,branchId) => (await apiClient.get(admin+'/bookings/'+encodeURIComponent(id),{params:{branch_id:branchId}})).data.data,
 staffBatch: async (ids,branchId) => (await apiClient.post(admin+'/bookings/batch',{booking_ids:ids},{params:{branch_id:branchId}})).data.data,
 lookup: async (code,branchId) => (await apiClient.post(admin+'/lookup',{code},{params:branchId?{branch_id:branchId}:{}})).data.data,
 logPrint: async (bookingId,ticketIds,mode,branchId) => (await apiClient.post(admin+'/print-log',{booking_id:bookingId,ticket_ids:ticketIds,print_type:mode},{params:{branch_id:branchId}})).data.data,
 catalog: branchId => get('/catalog'+(branchId?'?branch_id='+encodeURIComponent(branchId):'')),
 bookingCatalog: id => get('/bookings/'+encodeURIComponent(id)+'/catalog'),
 order: id => get('/bookings/'+encodeURIComponent(id)),
 saveCart: async (id,items) => (await apiClient.put('/concessions/bookings/'+encodeURIComponent(id),{items})).data.data,
 products: async () => (await apiClient.get(admin+'/products')).data.data,
 saveProduct: async p => (await (p.id?apiClient.put(admin+'/products/'+encodeURIComponent(p.id),p):apiClient.post(admin+'/products',p))).data.data,
 stock: (id,delta,reason) => apiClient.post(admin+'/products/'+encodeURIComponent(id)+'/stock',{delta,reason}),
 fulfillmentBranches: async signal => (await apiClient.get(admin+'/fulfillment/branches',{signal})).data.data,
 orders: async (branchId,signal) => (await apiClient.get(admin+'/orders',{params:{branch_id:branchId},signal})).data.data,
 fulfill: (code,status,branchId) => apiClient.post(admin+'/fulfill',{code,status},{params:{branch_id:branchId}}),
 report: async () => (await apiClient.get(admin+'/report')).data.data,
}
export const money = n => Number(n||0).toLocaleString('vi-VN')+' đ'
export const errorText = e => e.response?.data?.message || e.message || 'Có lỗi xảy ra'
export const categories = {POPCORN:'Bỏng ngô',DRINK:'Nước uống',COMBO:'Combo',SNACK:'Snack'}
