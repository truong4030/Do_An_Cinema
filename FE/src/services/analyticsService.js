import apiClient from './apiClient'

export async function getReportBranches(signal) {
  const { data } = await apiClient.get('/analytics/branches', { signal })
  if (!data?.success || !Array.isArray(data.data) || !data.data.length) {
    throw new Error('Không có chi nhánh để xem báo cáo.')
  }
  return data.data
}

// Keep the dates and branch on every drill-down. Stock is a current snapshot.
export async function getReport(scope, report, options = {}, signal) {
  const { branchId, branchIds, startDate, endDate, channel, method } = scope
  const revenue = report !== 'inventory' && report !== 'occupancy'
  const params = { ...options }
  if (branchId) params.branch_id = branchId
  if (report !== 'inventory') {
    params.start_date = startDate
    params.end_date = endDate
  }
  if (revenue && channel) params.booking_type = channel
  if (revenue && method) params.payment_method = method

  const path = revenue ? '/analytics/revenue/' : '/analytics/'
  if(params.format==='xlsx'){
    const file=await apiClient.get(path+report,{params,signal,responseType:'blob'})
    if(!file.headers['content-type']?.includes('spreadsheetml'))throw new Error('Không nhận được báo cáo Excel')
    const link=document.createElement('a')
    link.href=URL.createObjectURL(file.data)
    link.download='HQ-'+report+'.xlsx'
    link.click()
    setTimeout(()=>URL.revokeObjectURL(link.href),30000)
    return
  }
  const { data } = await apiClient.get(path + report, { params, signal })
  const served = data?.meta?.branch_ids
  const expected = branchId ? [branchId] : branchIds
  if (!Array.isArray(served) || served.length !== expected.length || expected.some(id => !served.includes(id))) {
    throw new Error('Phạm vi chi nhánh đã thay đổi. Hãy làm mới báo cáo.')
  }
  if (!data.success || (report === 'total' ? !data.data : !Array.isArray(data.data))) {
    throw new Error('Dữ liệu báo cáo không hợp lệ.')
  }
  // Charts request complete series. Detail tables paginate independently.
  if (params.limit === 1000 && data.data.length === 1000 && ['by-branch', 'time'].includes(report)) {
    const next = { ...options, offset: (options.offset || 0) + params.limit }
    return data.data.concat(await getReport(scope, report, next, signal))
  }
  return data.data
}
