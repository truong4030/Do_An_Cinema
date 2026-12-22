import { useEffect, useMemo, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { FaBuilding } from 'react-icons/fa'
import AdminLayout from './AdminLayout'
import { cinemaService } from '../../services/cinemaService'
import { branchPath, operationMessage, operationsFor } from '../../services/cinemaOperations'

export function withOperations(section, Page) {
  return function ScopedPage() {
    const location = useLocation()
    const navigate = useNavigate()
    const user = JSON.parse(localStorage.getItem('adminUser') || '{}')
    const storageKey = 'cinema.operations.' + user.id
    const [branches, setBranches] = useState(null)
    const [error, setError] = useState('')
    const [retry, setRetry] = useState(0)
    const permission = section === 'showtimes' ? 'manage_showtimes' : section === 'seats' ? 'manage_seats' : 'view_rooms'
    useEffect(() => {
      let live = true
      setError('')
      setBranches(null)
      cinemaService.workspaces().then(rows => {
        if (live) setBranches(rows.filter(b => b.status === 'ACTIVE' && b[permission]))
      }).catch(err => { if (live) setError(operationMessage(err)) })
      return () => { live = false }
    }, [permission, storageKey, retry])

    const requested = new URLSearchParams(location.search).get('branch_id')
    const preferred = requested ?? sessionStorage.getItem(storageKey)
    const current = branches?.find(b => b.id === preferred) || (!preferred && !requested && branches?.[0])
    const id = current?.id
    const services = useMemo(() => id ? operationsFor(id) : null, [id])
    useEffect(() => {
      if (!id) return
      sessionStorage.setItem(storageKey, id)
      if (requested !== id) navigate(branchPath(location.pathname+location.search,id),{replace:true})
    }, [id, storageKey, requested, navigate, location.pathname, location.search])

    function changeBranch(event) {
      if (location.pathname !== '/admin/'+section &&
          !window.confirm('Đổi chi nhánh và bỏ các thay đổi chưa lưu?')) return
      navigate(branchPath('/admin/'+section,event.target.value))
    }

    return <AdminLayout operations>
      <section className="mb-6 flex flex-wrap items-center gap-4 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <div className="flex items-center gap-3">
          <span className="rounded-lg bg-blue-50 p-3 text-blue-700"><FaBuilding /></span>
          <label className="font-semibold text-slate-800" htmlFor="operation-branch">Chi nhánh quản lý</label>
        </div>
        {error ? <div role="alert" className="text-red-700">{error} <button className="underline" onClick={()=>setRetry(n=>n+1)}>Thử lại</button></div>
         : !branches ? <p>Đang tải chi nhánh…</p>
         : !branches.length ? <p role="alert">Bạn chưa có quyền thực hiện chức năng này tại rạp đang hoạt động.</p>
         : <>
           <select id="operation-branch" value={id || ''} onChange={changeBranch}
             className="min-w-0 w-full sm:w-auto sm:flex-1 max-w-lg rounded-lg border border-slate-300 bg-white px-3 py-2.5 font-medium text-slate-900 focus:ring-2 focus:ring-blue-600">
             {!id && <option value="" disabled>Chọn chi nhánh</option>}
             {branches.map(b=><option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}
           </select>
           {id ? <span className="text-sm text-emerald-800 bg-emerald-50 px-3 py-1 rounded-full">Đang hoạt động</span>
            : <p role="alert" className="text-amber-800">Chi nhánh đã chọn không khả dụng. Vui lòng chọn lại.</p>}
         </>}
      </section>
      {id && requested===id && <Page key={id+location.pathname} {...services}
        scoped={path=>branchPath(path,id)} branch={current}/>}
    </AdminLayout>
  }
}
