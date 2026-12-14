import {useEffect,useState} from 'react'
import {permissionService as api, roleNames} from '../../services/permissionService'
import {errorText} from '../../services/concessionService'

const conflict=u=>u.role==='ticket_staff'&&u.branches.length>1
export default function StaffAssignments({branches}){
 const [rows,setRows]=useState(null)
 const [query,setQuery]=useState('')
 const [active,setActive]=useState(null)
 const [draft,setDraft]=useState([])
 const [busy,setBusy]=useState(false)
 const [error,setError]=useState('')
 const [notice,setNotice]=useState('')
 const [revision,setRevision]=useState(0)
 const [only,setOnly]=useState(false)
 useEffect(()=>{
   let live=true
   api.assignments().then(list=>{
     if(!live)return
     setRows(list.sort((a,b)=>Number(conflict(b))-Number(conflict(a))))
     if(window.location.hash==='#phan-cong'&&!revision) document.getElementById('phan-cong')?.scrollIntoView()
   }).catch(e=>{if(live)setError(errorText(e))})
   return()=>{live=false}
 },[revision])
 const names=ids=>ids.map(id=>branches.find(b=>b.id===id)?.code||id).sort().join(', ')||'Chưa phân công'
 const total=rows?.filter(conflict).length||0
 const filtered=rows?.filter(u=>(!only||conflict(u))&&[u.name,u.email,roleNames[u.role],names(u.branches)].join(' ').toLowerCase().includes(query.toLowerCase().trim()))
 const save=async user=>{
   if(!window.confirm(user.name+'\n'+names(user.branches)+' → '+names(draft)+'\nXác nhận thay đổi phân công?'))return
   setBusy(true);setError('');setNotice('')
   try{
     await api.transfer(user.id,user.branches,draft)
     setActive(null);setNotice('Đã lưu phân công cho '+user.name+'.')
     localStorage.setItem('accessRevision',String(Date.now()))
     setRevision(n=>n+1)
   }catch(e){setError(errorText(e))}
   finally{setBusy(false)}
 }
 return <section id="phan-cong" className="bg-white border rounded-xl p-5 scroll-mt-24 space-y-3">
   <h2 className="font-bold text-lg">Phân công và điều chuyển nhân viên</h2>
   <p className="text-sm text-slate-600">Quản lý có thể phụ trách nhiều rạp. Nhân viên bán vé chỉ làm việc tại một rạp. Tài khoản chưa phân công không thể thao tác tại quầy.</p>
   {total>0&&<div className="bg-amber-50 rounded-lg p-3 text-amber-900"><b>{total} tài khoản bán vé cần chọn lại chi nhánh.</b> Các phân công cũ được giữ lại. Tạm dừng thao tác đến khi Admin chọn một rạp.</div>}
   <div className="flex flex-wrap gap-3 items-center text-sm">
    <input type="search" className="border rounded-lg p-2 flex-1 min-w-0" placeholder="Tìm tên, email, vai trò hoặc mã rạp" value={query} onChange={e=>setQuery(e.target.value)}/>
    <label><input type="checkbox" checked={only} onChange={e=>setOnly(e.target.checked)}/> Chỉ xem xung đột</label>
    <button className="text-blue-700" disabled={busy} onClick={()=>{setActive(null);setError('');setRevision(n=>n+1)}}>Tải lại</button>
   </div>
   {error&&<p role="alert" className="text-red-700">{error}</p>}
   {notice&&<p role="status" className="text-green-700">{notice}</p>}
   {!rows?'Đang tải…':!filtered.length?'Không có nhân viên phù hợp.':filtered.map(u=>
    <article key={u.id} className="py-3 border-t text-sm space-y-2">
      <div className="flex flex-wrap gap-3 items-center">
        <div className="flex-1 min-w-[150px] break-all"><b>{u.name}</b><div className="text-slate-500">{u.email}</div></div>
        <span>{roleNames[u.role]}{u.status!=='ACTIVE'&&' · '+u.status}</span>
        <span className={conflict(u)?'text-red-700 font-semibold':'text-slate-700'}>{names(u.branches)}</span>
        <button className="text-blue-700 border rounded-lg py-2 px-3 disabled:opacity-40" disabled={busy||(!conflict(u)&&u.status!=='ACTIVE')} onClick={()=>{setActive(u.id);setDraft(conflict(u)?[]:u.branches);setNotice('');setError('')}}>{conflict(u)?'Giải quyết':'Phân công'}</button>
      </div>
      {active===u.id&&<div className="bg-slate-50 rounded-lg p-3 space-y-3">
        <div className="flex flex-wrap gap-3">{branches.filter(b=>u.status==='ACTIVE'||u.branches.includes(b.id)).map(b=>
          <label key={b.id} className="inline-flex items-center gap-2"><input type={u.role==='ticket_staff'?'radio':'checkbox'} name={'site-'+u.id} checked={draft.includes(b.id)}
            onChange={e=>setDraft(u.role==='ticket_staff'?[b.id]:e.target.checked?[...draft,b.id]:draft.filter(id=>id!==b.id))}/>
            {b.code} – {b.name}{b.status==='DRAFT'?' (chuẩn bị)':''}</label>)}</div>
        <p>{names(u.branches)} → <b>{names(draft)}</b></p>
        <button className="px-3 py-2 bg-blue-700 disabled:opacity-40 text-white rounded-lg mr-4" disabled={busy||(u.role==='ticket_staff'&&draft.length!==1)||names(draft)===names(u.branches)} onClick={()=>save(u)}>Lưu phân công</button>
        <button disabled={busy} onClick={()=>setActive(null)}>Hủy</button>
      </div>}
    </article>)}
 </section>
}
