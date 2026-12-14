import { useEffect, useState } from 'react'
import { FiRefreshCw } from 'react-icons/fi'
import { getReport } from '../../../services/analyticsService'

export function Loading() {
  return <div role="status" className="flex items-center justify-center gap-3 py-16 text-sm text-slate-600">
    <FiRefreshCw className="animate-spin" /> Đang tải báo cáo…
  </div>
}

export function Failure({ error, retry }) {
  const message = error.response?.data?.message ||
    (error.isAxiosError ? 'Không thể kết nối đến dịch vụ báo cáo.' : error.message)
  return <div role="alert" className="rounded-xl bg-red-50 border border-red-200 p-5 text-sm text-red-900">
    {message}
    <button type="button" onClick={retry} className="ml-3 font-semibold underline">Thử lại</button>
  </div>
}

// A request is a named tuple [report, options, optional date range].
// Only render results for the exact scope and request set currently on screen.
export default function ReportData({ scope, requests, children }) {
  const [result, setResult] = useState(null)
  const [retry, setRetry] = useState(0)
  const query = JSON.stringify({ scope, requests, retry })

  useEffect(() => {
    const controller = new AbortController()
    const { scope: filters, requests: batch } = JSON.parse(query)
    const runs = Object.entries(batch).map(async ([key, [report, params, period]]) => {
      const rows = await getReport({ ...filters, ...period }, report, params, controller.signal)
      return [key, rows]
    })
    Promise.all(runs).then(entries => {
      if (!controller.signal.aborted) setResult({ query, data: Object.fromEntries(entries) })
    }).catch(error => {
      if (!controller.signal.aborted) setResult({ query, error })
    })
    return () => controller.abort()
  }, [query])

  if (result?.query !== query) return <Loading />
  if (result.error) return <Failure error={result.error} retry={() => setRetry(n => n + 1)} />
  return children(result.data)
}
