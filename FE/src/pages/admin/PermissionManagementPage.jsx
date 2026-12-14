import {Fragment, useEffect, useState} from 'react'
import {Link} from 'react-router-dom'
import {FiLock,FiSearch,FiChevronDown,FiChevronRight} from 'react-icons/fi'
import AdminLayout from '../../components/admin/AdminLayout'
import {changeGrants, permissionService as api, refreshAccess, roleNames} from '../../services/permissionService'
import {errorText} from '../../services/concessionService'

const groups = ['Hệ thống và nhân sự','Vận hành rạp','Bán vé và soát vé','Bỏng nước và kho','Khuyến mãi, tin tức và Chatbot','Báo cáo và thống kê']
const roles = Object.keys(roleNames)
const button='inline-flex items-center justify-center gap-1 px-3 py-2 border rounded-lg text-sm font-medium bg-white hover:bg-blue-50 disabled:opacity-50'
const primary='bg-blue-700 text-white rounded-lg font-semibold text-sm px-4 py-2 hover:bg-blue-800 disabled:opacity-40'
const normalize = s=>s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g,'').replace(/đ/g,'d')
const diff = (a,b)=>a.filter(code=>!b.includes(code))

function Changes({before,after,label}){
  return <div className="text-sm break-words">
    {!!diff(after,before).length && <div className="text-emerald-800">+ {diff(after,before).map(label).join(', ')}</div>}
    {!!diff(before,after).length && <div className="text-red-700">− {diff(before,after).map(label).join(', ')}</div>}
  </div>
}
function History({label}){
  const [items,setItems]=useState(null)
  const [error,setError]=useState('')
  useEffect(()=>{api.history().then(setItems).catch(e=>setError(errorText(e)))},[])
  return <section className="bg-white rounded-xl border p-5">
    <h2 className="text-lg font-semibold">200 thay đổi gần nhất</h2>
    {error || (!items ? 'Đang tải…' : !items.length ? 'Chưa có thay đổi.' : items.map(entry=>
      <article key={entry.id} className="py-4 border-b space-y-1">
        <div className="text-xs text-slate-500">{new Date(entry.created_at).toLocaleString('vi-VN',{timeZone:'Asia/Ho_Chi_Minh'})} · {entry.actor_name}</div>
        <div className="font-semibold break-words">{entry.action==='assignment'?'Phân công':'Phân quyền'} · {roleNames[entry.subject]||entry.subject}</div>
        <Changes before={entry.before_values} after={entry.after_values} label={label}/>
      </article>))}
  </section>
}
export default function PermissionManagementPage(){
  const [saved,setSaved]=useState(null)
  const [draft,setDraft]=useState(null)
  const [query,setQuery]=useState('')
  const [mobileRole,setMobileRole]=useState('admin')
  const roleColumn=role=>role===mobileRole?'':'hidden md:table-cell'
  const [filter,setFilter]=useState('')
  const [technical,setTechnical]=useState(false)
  const [collapsed,setCollapsed]=useState({})
  const [preview,setPreview]=useState(false)
  const [busy,setBusy]=useState(false)
  const [history,setHistory]=useState(false)
  const [message,setMessage]=useState('')
  const [error,setError]=useState('')
  const rules=saved?.rules||[]
  const label=code=>rules.find(r=>r.code===code)?.label||code
  const delta=roles.reduce((n,role)=>n+rules.filter(r=>saved.grants[role].includes(r.code)!==draft[role].includes(r.code)).length,0)
  function apply(policy){setSaved(policy);setDraft(policy.grants);setPreview(false);setError('')}
  function load(){setBusy(true);api.policy().then(apply).catch(e=>setError(errorText(e))).finally(()=>setBusy(false))}
  useEffect(()=>{load()},[])
  useEffect(()=>{
    if(!delta) return
    const warn=e=>{e.preventDefault();e.returnValue=''}
    window.addEventListener('beforeunload',warn)
    return ()=>window.removeEventListener('beforeunload',warn)
  },[delta])
  function update(role,subset,on){
    const codes=subset.filter(r=>!r.locked&&r.eligible.includes(role)).map(r=>r.code)
    const next=changeGrants(rules,draft[role],codes,on)
    const related=diff(on?diff(next,draft[role]):diff(draft[role],next),codes)
    setMessage(related.length?(on?'Đã chọn thêm quyền cần thiết · ':'Đã gỡ các quyền phụ thuộc · ')+related.map(label).join(', '):'')
    setDraft({...draft,[role]:next})
  }
  const restore=()=>{
    setDraft(Object.fromEntries(roles.map(role=>[role,rules.filter(r=>r.defaults.includes(role)).map(r=>r.code)])))
    setMessage('Đã nạp cấu hình đề xuất cho ba vai trò. Kiểm tra thay đổi trước khi lưu.')
  }
  async function save(){
    setBusy(true)
    try {
      apply(await api.save(saved.revision,draft))
      localStorage.setItem('accessRevision',String(Date.now()))
      refreshAccess()
      setMessage('Đã lưu phân quyền cho toàn hệ thống.')
    }catch(e){setError(errorText(e));setPreview(false)}
    finally{setBusy(false)}
  }
  function bulk(role,subset,title){
    const list=subset.filter(r=>r.eligible.includes(role)&&!r.locked)
    const all=list.every(r=>draft[role].includes(r.code))
    if(!list.length)return null
    return <button type="button" className="text-xs text-blue-700 hover:underline font-medium" title={title+' · '+roleNames[role]}
      onClick={()=>update(role,list,!all)}>{all?'Bỏ chọn':'Chọn hết'} ({list.filter(r=>draft[role].includes(r.code)).length}/{list.length})</button>
  }
  const visible=rules.filter(r=>(!filter||String(r.section)===filter)&&normalize(r.label+' '+r.code+' '+groups[r.section-1]).includes(normalize(query.trim())))
  return <AdminLayout>
    <div className="max-w-6xl mx-auto space-y-4 min-w-0">
      <div className="flex flex-wrap justify-between gap-3 items-center">
        <div><h1 className="text-2xl font-bold text-slate-900">Quản lý phân quyền</h1>
          <p className="text-sm text-slate-600 mt-1">Quyền dùng chung theo vai trò. <Link className="text-blue-700 underline" to="/admin/cinemas#phan-cong">Phân công theo chi nhánh</Link></p>
        </div>
        <button className={button} onClick={()=>setHistory(!history)}>{history?'Bảng phân quyền':'Lịch sử thay đổi'}</button>
      </div>
      {error&&<div role="alert" className="bg-red-50 rounded-lg p-3 text-red-800">{error} <button className="underline" disabled={busy} onClick={()=>{if(!delta||window.confirm('Bỏ bản nháp và tải lại?'))load()}}>Tải lại</button></div>}
      {message&&<div role="status" className="p-3 bg-blue-50 text-blue-900 rounded-lg text-sm">{message}</div>}
      {history?<History label={label}/>:!saved?busy&&'Đang tải…':<>
        <section className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          {roles.map((role,i)=><div key={role} className="p-4 rounded-xl border bg-white">
            <div className="flex justify-between gap-1 text-sm font-semibold"><span>{roleNames[role]}</span>
              <span className="text-blue-700">{draft[role].length}/{rules.filter(r=>r.eligible.includes(role)).length}</span></div>
            <p className="text-sm text-slate-500 mb-2">{['Toàn hệ thống · 4 quyền cố định','Một hoặc nhiều chi nhánh','Một chi nhánh duy nhất'][i]}</p>
            {bulk(role,rules,'Toàn bộ quyền có thể chỉnh')}
          </div>)}
        </section>
        <section className="border bg-white rounded-xl overflow-hidden">
          <div className="flex flex-wrap gap-3 p-4 items-center text-sm">
            <label className="flex items-center gap-2 border px-3 rounded-lg w-full sm:flex-1 min-w-0"><FiSearch/><input type="search" placeholder="Tìm tên hoặc mã quyền" aria-label="Tìm quyền" className="min-w-0 py-2 w-full" value={query} onChange={e=>{setQuery(e.target.value);setCollapsed({})}}/></label>
            <select aria-label="Vai trò hiển thị" className="md:hidden w-full p-2 rounded-lg border bg-blue-50" value={mobileRole} onChange={e=>setMobileRole(e.target.value)}>
              {roles.map(role=><option key={role} value={role}>{roleNames[role]}</option>)}
            </select>
            <select aria-label="Nhóm quyền" className="border rounded-lg p-2 max-w-full" value={filter} onChange={e=>setFilter(e.target.value)}>
              <option value="">Tất cả {groups.length} nhóm</option>{groups.map((name,i)=><option key={name} value={i+1}>{name}</option>)}
            </select>
            <label className="flex gap-2 items-center"><input type="checkbox" checked={technical} onChange={e=>setTechnical(e.target.checked)}/>Hiện mã quyền</label>
          </div>
          <div className="max-h-[55vh] overflow-auto">
            <table className="w-full text-sm table-fixed">
              <thead className="sticky top-0 bg-slate-800 text-white z-10"><tr><th className="p-3 text-left w-[62%] md:w-[40%]">Chức năng ({visible.length})</th>
                {roles.map(role=><th key={role} className={"p-2 font-medium "+roleColumn(role)}>{roleNames[role]}</th>)}</tr></thead>
              <tbody>{groups.map((name,i)=>{
                const subset=visible.filter(r=>r.section===i+1)
                if(!subset.length)return null
                const open=!collapsed[i]
                return <Fragment key={name}>
                  <tr className="bg-slate-100"><th className="text-left p-3"><button aria-expanded={open} className="flex text-left items-center gap-2" onClick={()=>setCollapsed({...collapsed,[i]:open})}>{open?<FiChevronDown/>:<FiChevronRight/>}{name}</button></th>
                    {roles.map(role=><td className={"text-center "+roleColumn(role)} key={role}>{bulk(role,subset,name)}</td>)}</tr>
                  {open&&subset.map(rule=><tr key={rule.code} className="border-t hover:bg-blue-50">
                    <th scope="row" className="text-left font-medium px-4 py-3 break-words">{rule.label}
                      {technical&&<code className="block text-xs text-blue-700">{rule.code}</code>}
                      {!!rule.requires.length&&<span className="block text-xs font-normal text-slate-500">Cần {rule.requires.map(label).join(', ')}</span>}
                    </th>
                    {roles.map(role=>{
                      const checked=draft[role].includes(rule.code)
                      return <td key={role} className={roleColumn(role)+' text-center '+(checked!==saved.grants[role].includes(rule.code)?'bg-amber-50':'')}>
                        {!rule.eligible.includes(role)?<span className="text-gray-400" title="Không áp dụng">—</span>:rule.locked?
                          <span title="Quyền cố định" className="inline-flex gap-1 text-xs items-center text-slate-600"><FiLock/>Cố định</span>:
                          <input className="w-5 h-5 accent-blue-700 cursor-pointer" type="checkbox" aria-label={roleNames[role]+' · '+rule.label} checked={checked} onChange={e=>update(role,[rule],e.target.checked)}/>}
                      </td>})}
                  </tr>)}
                </Fragment>
              })}</tbody>
            </table>
            {!visible.length&&<p className="text-center p-6">Không tìm thấy quyền phù hợp.</p>}
          </div>
          <div className="p-4 pr-20 flex items-center gap-2 flex-wrap border-t">
            <span className="text-sm text-slate-600 flex-1">{delta} thay đổi</span>
            <button className={button} onClick={restore}>Khôi phục mặc định</button>
            <button disabled={!delta} className={button} onClick={()=>{setDraft(saved.grants);setMessage('')}}>Đặt lại</button>
            <button disabled={!delta||busy} className={primary} onClick={()=>setPreview(true)}>Lưu thay đổi</button>
          </div>
        </section>
        <p className="text-xs text-slate-600">Dấu gạch ngang là quyền không áp dụng. Chọn một quyền sẽ chọn các quyền cần thiết. Gỡ quyền cần thiết sẽ gỡ cả những quyền phụ thuộc.</p>
        {preview&&<div className="fixed inset-0 z-[100] bg-slate-950/50 flex items-center justify-center p-4">
          <section role="dialog" aria-modal="true" aria-label="Xác nhận phân quyền" className="bg-white rounded-xl shadow-xl p-6 max-w-xl w-full max-h-[85vh] overflow-auto space-y-4">
            <h2 className="text-lg font-bold">Xác nhận {delta} thay đổi</h2>
            <p className="text-sm text-slate-600">Quyền mới có hiệu lực trên tất cả các chi nhánh của từng vai trò, kể cả phiên đang đăng nhập.</p>
            {roles.map(role=>rules.some(r=>draft[role].includes(r.code)!==saved.grants[role].includes(r.code))&&<div key={role}>
              <strong>{roleNames[role]}</strong><Changes before={saved.grants[role]} after={draft[role]} label={label}/></div>)}
            <footer className="flex justify-end gap-3"><button disabled={busy} className={button} onClick={()=>setPreview(false)}>Quay lại</button>
              <button disabled={busy} className={primary} onClick={save}>{busy?'Đang lưu…':'Xác nhận lưu'}</button></footer>
          </section>
        </div>}
      </>}
    </div>
  </AdminLayout>
}
