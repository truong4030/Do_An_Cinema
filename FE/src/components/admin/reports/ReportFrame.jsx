import {has} from '../../../services/permissionService'
import { useEffect, useState } from 'react'
import { FiMapPin, FiRefreshCw } from 'react-icons/fi'
import AdminLayout from '../AdminLayout'
import { getReportBranches } from '../../../services/analyticsService'
import { Loading, Failure } from './ReportData'
import { defaultBranch } from './reportUtils'
import './reports.css'

export default function ReportFrame({ title, subtitle, children }) {
  const [branches, setBranches] = useState(null)
  const [branchId, setBranchId] = useState('')
  const [error, setError] = useState(null)
  const [revision, setRevision] = useState(0)
  const user = JSON.parse(localStorage.getItem('adminUser') || '{}')
  const storageKey = 'analytics.branch.' + user.id

  useEffect(() => {
    const controller = new AbortController()
    getReportBranches(controller.signal).then(rows => {
      if (controller.signal.aborted) return
      const choice = defaultBranch(rows, sessionStorage.getItem(storageKey))
      setBranchId(choice || (has('report_compare')?'':rows[0]?.id))
      setBranches(rows)
    }).catch(err => {
      if (!controller.signal.aborted) setError(err)
    })
    return () => controller.abort()
  }, [revision, storageKey])

  const refresh = () => {
    setBranches(null)
    setError(null)
    setRevision(n => n + 1)
  }

  const choose = id => {
    if (id && !branches.some(b => b.id === id)) return
    sessionStorage.setItem(storageKey, id)
    setBranchId(id)
  }

  const all = user.role === 'admin' ? 'Tất cả chi nhánh' : 'Tất cả rạp phụ trách'
  return <AdminLayout>
    <div className="hq-reports space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 className="text-2xl font-bold tracking-tight text-slate-900">{title}</h2>
          <p className="mt-1 text-sm text-slate-500">{subtitle}</p>
        </div>
        {branches && <div className="flex gap-2 max-w-full min-w-0">
          <div className="relative min-w-0">
            <FiMapPin aria-hidden className="absolute top-3 left-3 text-blue-700" />
            <select aria-label="Chi nhánh báo cáo" className="report-input w-full max-w-sm pl-9 font-medium"
              value={branchId} title={branches.find(b => b.id === branchId)?.name || all}
              disabled={branches.length === 1} onChange={e => choose(e.target.value)}>
              {has('report_compare') && branches.length > 1 && <option value="">{all} ({branches.length})</option>}
              {branches.map(b => <option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}
            </select>
          </div>
          <button type="button" className="report-input hover:text-blue-700" onClick={refresh}
            title="Làm mới báo cáo" aria-label="Làm mới báo cáo"><FiRefreshCw /></button>
        </div>}
      </div>
      {error ? <Failure error={error} retry={refresh} /> : !branches ? <Loading /> :
        children({ branchId, branchIds: branches.map(b => b.id) }, choose)}
    </div>
  </AdminLayout>
}
