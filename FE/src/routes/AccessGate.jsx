import { Fragment, useEffect, useState } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { canOpen, landing, currentStaff, permissionService } from '../services/permissionService'

export default function AccessGate({children}) {
  const {pathname} = useLocation()
  const [staff,setStaff] = useState(null)
  const [error,setError] = useState('')
  const token = localStorage.getItem('adminToken')
  useEffect(()=>{
    if (!token) return
    let active = true, seq = 0
    async function refresh(){
      const request = ++seq
      try {
        const next = await permissionService.me()
        if(!active || request!==seq || token!==localStorage.getItem('adminToken')) return
        if(!Array.isArray(next.permissions) || !Array.isArray(next.branches)) throw new Error()
        const previous = currentStaff()
        localStorage.setItem('adminUser',JSON.stringify({...previous,...next}))
        setStaff(next)
        setError('')
        window.dispatchEvent(new Event('adminUserUpdated'))
      } catch(e) {
        if(active && request===seq) setError(e.response?.data?.message || 'Chưa xác minh được quyền. Hệ thống sẽ tự kiểm tra lại.')
      }
    }
    const onStorage = event => {
      if(event.key==='adminToken' || event.key===null) window.location.reload()
      else if(event.key==='accessRevision') refresh()
    }
    refresh()
    const timer = setInterval(refresh,15000)
    window.addEventListener('storage',onStorage)
    window.addEventListener('accessChanged',refresh)
    window.addEventListener('focus',refresh)
    return ()=>{
      active=false
      clearInterval(timer)
      window.removeEventListener('storage',onStorage)
      window.removeEventListener('accessChanged',refresh)
      window.removeEventListener('focus',refresh)
    }
  },[token])
  if(!token) return <Navigate to="/admin/login" replace/>
  if(!staff && !error) return <p className="p-8">Đang xác minh quyền truy cập…</p>
  const home = staff && landing(staff)
  if(error || !home) return <main className="max-w-lg mx-auto my-20 p-6 bg-white rounded-xl shadow">
    <h1 className="font-bold text-xl mb-3">HQ Cinema</h1>
    <p role="alert">{error || (staff.conflict ? 'Tài khoản bán vé đang được phân công tại nhiều rạp. Vui lòng liên hệ Admin để chọn một chi nhánh.' :
       !staff.branches.length ? 'Tài khoản chưa được phân công chi nhánh.' : 'Chưa có chức năng được cấp. Hãy liên hệ Admin.')}</p>
    <button className="text-blue-700 mt-4" onClick={()=>{localStorage.removeItem('adminToken');localStorage.removeItem('adminUser');window.location.replace('/admin/login')}}>Đăng xuất</button>
  </main>
  if(!canOpen(pathname,staff)) return <Navigate to={home} replace/>
  return <Fragment key={JSON.stringify(staff)}>{children}</Fragment>
}
