import apiClient from './apiClient'
const get = async path => (await apiClient.get('/concessions'+path)).data.data
const admin = '/admin/concessions'
export const concessionService = {
 catalog: () => get('/catalog'),
 order: id => get('/bookings/'+encodeURIComponent(id)),
 saveCart: async (id,items) => (await apiClient.put('/concessions/bookings/'+encodeURIComponent(id),{items})).data.data,
 products: async () => (await apiClient.get(admin+'/products')).data.data,
 saveProduct: async p => (await (p.id?apiClient.put(admin+'/products/'+encodeURIComponent(p.id),p):apiClient.post(admin+'/products',p))).data.data,
 stock: (id,delta,reason) => apiClient.post(admin+'/products/'+encodeURIComponent(id)+'/stock',{delta,reason}),
 orders: async () => (await apiClient.get(admin+'/orders')).data.data,
 fulfill: (code,status) => apiClient.post(admin+'/fulfill',{code,status}),
 report: async () => (await apiClient.get(admin+'/report')).data.data,
}
export const money = n => Number(n||0).toLocaleString('vi-VN')+' đ'
export const errorText = e => e.response?.data?.message || e.message || 'Có lỗi xảy ra'
export const categories = {POPCORN:'Bỏng ngô',DRINK:'Nước uống',COMBO:'Combo',SNACK:'Snack'}
