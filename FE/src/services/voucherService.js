import apiClient from './apiClient'

const data = async (request) => (await request).data.data
export const voucherService = {
  list: () => data(apiClient.get('/vouchers')),
  mine: () => data(apiClient.get('/vouchers/me')),
  claim: (id) => data(apiClient.post('/vouchers/' + id + '/claim')),
  checkout: (id) => data(apiClient.get('/bookings/' + id + '/checkout')),
  confirm: (id, userVoucherId) => data(apiClient.post('/bookings/' + id + '/checkout', {
    user_voucher_id: userVoucherId || '',
  })),
  branches: () => data(apiClient.get('/admin/vouchers/branches')),
  adminList: () => data(apiClient.get('/admin/vouchers')),
  create: (voucher) => data(apiClient.post('/admin/vouchers', voucher)),
  status: (id, status) => data(apiClient.patch('/admin/vouchers/' + id + '/status', { status })),
}
export const money = (amount) => new Intl.NumberFormat('vi-VN', {style:'currency',currency:'VND'}).format(amount || 0)
export const voucherLabel = (v) => v.discount_type === 'PERCENTAGE' ? v.discount_value + '%' : money(v.discount_value)
export const errorText = (e) => e.response?.data?.error || e.response?.data?.message || 'Không thể xử lý yêu cầu. Vui lòng thử lại.'

export const voucherScopeLabel = v => v.branch_scope === 'SELECTED' ? (v.branch_names || 'Chi nhánh được chọn') : 'Toàn hệ thống'
