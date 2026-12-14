import apiClient from './apiClient'

const base = '/admin/cinemas/access'
const body = res => res.data.data
export const permissionService = {
  me: () => apiClient.get(base + '/me').then(body),
  policy: () => apiClient.get(base + '/policy').then(body),
  save: (revision, grants) => apiClient.put(base + '/policy', {revision, grants}).then(body),
  history: () => apiClient.get(base + '/history').then(body),
  assignments: () => apiClient.get(base + '/assignments').then(body),
  transfer: (id,previous,branches) => apiClient.put(base + '/assignments/' + encodeURIComponent(id),{previous,branches}).then(body),
}
export const roleNames = {admin:'Quản trị viên',manager_staff:'Quản lý rạp',ticket_staff:'Nhân viên bán vé'}
export const currentStaff = () => JSON.parse(localStorage.getItem('adminUser') || '{}')
export const has = (code,user=currentStaff()) => !!user.permissions?.includes(code)
export const refreshAccess = () => window.dispatchEvent(new Event('accessChanged'))
export const destinations = {
  dashboard:'dashboard_view', cinemas:'branch_manage', permissions:'permission_manage', staff:'staff_manage',
  'branch-workspace':['branch_manage','branch_setup','room_view','stock_price','stock_manage','stock_history'],
  rooms:'room_view', seats:'seat_manage', showtimes:'showtime_manage', movies:'movie_manage',
  'box-office':'pos_sell', 'ticket-search':'ticket_view', 'concession-orders':'concession_fulfill',
  concessions:'concession_manage', vouchers:'voucher_manage', revenue:'report_view', news:'news_manage',
  'chatbot-documents':'chatbot_documents','chatbot-catalog':'chatbot_catalog',
}
export function canOpen(path,user=currentStaff()){
  const [, ,key,sub] = path.split('/')
  const code = key==='rooms' && sub ? 'room_manage' : destinations[key]
  return Array.isArray(code) ? code.some(c=>has(c,user)) : !!code && has(code,user)
}
export function landing(user){
  const paths = user.role==='ticket_staff' ? ['box-office','ticket-search','concession-orders','dashboard'] : Object.keys(destinations)
  return paths.map(p=>'/admin/'+p).find(path=>canOpen(path,user))
}
export function changeGrants(rules, initial, selected, enabled){
  const next = new Set(initial)
  const visit = code => {
    const rule = rules.find(r=>r.code===code)
    if(!rule || rule.locked || next.has(code)===enabled) return
    if(enabled){
      next.add(code)
      rule.requires.forEach(visit)
    } else {
      next.delete(code)
      rules.filter(r=>r.requires.includes(code)).forEach(r=>visit(r.code))
    }
  }
  selected.forEach(visit)
  return [...next].sort()
}
