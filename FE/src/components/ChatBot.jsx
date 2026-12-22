import { useEffect, useRef, useState } from 'react'
import { FaRobot } from 'react-icons/fa'
import { FiMapPin, FiRefreshCw, FiSend, FiX } from 'react-icons/fi'
import { Link, useLocation } from 'react-router-dom'
import { chatbotService } from '../services/chatbotApi'
import { cinemaService } from '../services/cinemaService'

const welcome = {
  bot: true,
  text: 'Chào bạn! Bạn muốn xem phim ở rạp nào? Chọn chi nhánh hoặc nhắn tên rạp để mình tra cứu.',
}
const prompts = ['Lịch chiếu', 'Giá vé', 'Ghế trống', 'Bỏng nước', 'Ưu đãi', 'Địa chỉ rạp']
const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i

function ChatSession({ close, initialBranch, showtime, checkout }) {
  const greeting = checkout ? {
    bot: true, text: 'Mình sẽ tra cứu theo chi nhánh của đơn này. Bạn muốn kiểm tra voucher hay xem thực đơn?',
  } : welcome
  const [messages, setMessages] = useState([greeting])
  const [draft, setDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const [conversation, setConversation] = useState(null)
  const [branches, setBranches] = useState([])
  const [branchId, setBranchId] = useState(initialBranch)
  const [listError, setListError] = useState(false)
  const [retry, setRetry] = useState(0)
  const log = useRef(null)
  const request = useRef(null)
  const input = useRef(null)

  useEffect(() => {
    let current = true
    if (!checkout) cinemaService.listPublic().then(rows => {
      if (!current) return
      setBranches(rows)
      setListError(false)
    }).catch(() => { if (current) setListError(true) })
    return () => { current = false }
  }, [checkout, retry])

  useEffect(() => () => request.current?.abort(), [])
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight
  }, [messages, busy])

  const send = async (value, branch = branchId, slotId) => {
    const text = value.trim()
    if (!text || request.current) return
    const controller = new AbortController()
    request.current = controller
    const scopedShow = branch === initialBranch ? showtime : undefined
    setBusy(true)
    setMessages(existing => [...existing, { text }])
    setDraft('')
    try {
      const result = await chatbotService.sendMessage(text, conversation, {
        branchId: branch,
        showtimeId: slotId || scopedShow,
        signal: controller.signal,
      })
      if (controller.signal.aborted) return
      if (!result?.success) {
        setMessages(old => [...old, { bot: true, text: result?.message || 'Chưa thể kết nối. Bạn thử lại nhé.' }])
        return
      }
      const data = result.data
      setConversation(data.conversation_id)
      if (data.branch_id !== undefined) setBranchId(data.branch_id || '')
      setMessages(old => [...old, {
        bot: true, text: data.response || data.message,
        branch: data.branch_id, choices: data.showtimes,
      }])
    } catch {
      if (!controller.signal.aborted) setMessages(old => [...old, { bot: true, text: 'Chưa thể kết nối. Bạn thử lại nhé.' }])
    } finally {
      request.current = null
      if (!controller.signal.aborted) {
        setBusy(false)
        if (window.matchMedia('(pointer: fine)').matches) input.current?.focus()
      }
    }
  }

  const choose = id => {
    if (!id) {
      setConversation(null)
      setBranchId('')
      setMessages([greeting])
      setDraft('')
      return
    }
    const branch = branches.find(b => b.id === id)
    if (branch) send(branch.code, id)
  }

  return <>
    <header className="flex items-center gap-3 bg-red-700 px-4 py-3 text-white">
      <FaRobot size={22} aria-hidden />
      <div className="flex-1">
        <h2 className="text-base font-bold">Trợ lý HQ Cinema</h2>
        <p className="text-xs text-red-100">Lịch chiếu · Ghế trống · Ưu đãi</p>
      </div>
      <button type="button" aria-label="Cuộc trò chuyện mới" title="Cuộc trò chuyện mới" disabled={busy}
        onClick={() => choose('')} className="p-2 hover:bg-red-800 rounded-full"><FiRefreshCw /></button>
      <button type="button" aria-label="Đóng trò chuyện" onClick={close} className="p-2 hover:bg-red-800 rounded-full"><FiX size={19} /></button>
    </header>
    <div className="flex items-center gap-2 px-3 py-2 border-b text-sm">
      <FiMapPin className="text-red-700 shrink-0" />
      {checkout ? <span className="py-1">Theo chi nhánh của đơn đặt vé</span> : listError ?
        <button type="button" className="text-red-700 underline" onClick={() => setRetry(n => n + 1)}>Tải lại danh sách rạp</button> :
        <select aria-label="Rạp đang tư vấn" className="w-full min-w-0 bg-white py-1.5 font-medium"
          disabled={busy} value={branchId} onChange={e => choose(e.target.value)}>
          <option value="">Chọn chi nhánh</option>
          {branches.map(b => <option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}
        </select>}
    </div>
    <div ref={log} role="log" aria-label="Tin nhắn" className="flex-1 min-h-0 overflow-y-auto overscroll-contain bg-slate-50 p-3 space-y-3">
      {messages.map((item, i) => <div key={i} className={item.bot ? 'mr-3' : 'ml-8 text-right'}>
        <p className={'inline-block rounded-2xl text-left text-sm leading-relaxed whitespace-pre-line break-words px-3.5 py-2.5 max-w-full ' +
          (item.bot ? 'bg-white border border-slate-200 rounded-tl-sm' : 'bg-red-700 text-white rounded-tr-sm')}>{item.text}</p>
        {i === messages.length - 1 && item.choices?.map((slot, index) => (
          <div key={slot.id} className="mt-2 flex flex-wrap items-center justify-between gap-1 text-xs">
            <button type="button" disabled={busy} className="rounded-lg bg-white border p-2 font-medium hover:text-red-700"
              onClick={() => send('Suất số ' + (index + 1), item.branch, slot.id)}>
              Kiểm tra {slot.label.toLowerCase()}
            </button>
            {slot.remaining > 0 && uuid.test(slot.id) && uuid.test(item.branch) && <Link
              to={'/showtimes/' + slot.id + '/booking?branch_id=' + item.branch} onClick={close}
              className="rounded-lg px-3 py-2 font-semibold text-white bg-red-700 hover:bg-red-800">
              Chọn ghế
            </Link>}
          </div>
        ))}
      </div>)}
      {busy && <p role="status" className="text-xs text-slate-600">Đang tra cứu…</p>}
    </div>
    <div className="border-t px-3 pt-2 pb-3">
      <div className="flex flex-wrap gap-1.5 mb-2">
        {(checkout ? ['Voucher tốt nhất', 'Bỏng nước', 'Địa chỉ rạp'] : prompts).map(p =>
          <button type="button" key={p} disabled={busy} onClick={() => send(p)}
            className="border rounded-full border-red-200 text-red-800 bg-red-50 px-2.5 py-1.5 text-xs hover:bg-red-100">{p}</button>)}
      </div>
      <form className="flex items-center gap-2" onSubmit={e => { e.preventDefault(); send(draft) }}>
        <input ref={input} type="text" aria-label="Câu hỏi cho trợ lý" value={draft}
          onChange={e => setDraft(e.target.value)} placeholder="Nhập câu hỏi…" maxLength={1000}
          className="flex-1 min-w-0 rounded-xl px-3 py-2 border border-gray-300 focus:ring-red-500 focus:ring-2 text-base" />
        <button type="submit" disabled={!draft.trim() || busy} aria-label="Gửi tin nhắn"
          className="rounded-xl bg-red-700 p-3 text-white disabled:opacity-50"><FiSend /></button>
      </form>
    </div>
  </>
}

export default function ChatBot() {
  const { pathname, search } = useLocation()
  const [open, setOpen] = useState(false)
  const [started, setStarted] = useState(false)
  useEffect(() => {
    const reset = () => { setOpen(false); setStarted(false) }
    const changed = event => {
      if (!event.key || event.key === 'token' || event.key === 'adminToken') reset()
    }
    window.addEventListener('tokenChange', reset)
    window.addEventListener('storage', changed)
    return () => {
      window.removeEventListener('tokenChange', reset)
      window.removeEventListener('storage', changed)
    }
  }, [])
  const checkout = pathname.match(/^\/booking\/([^/]+)\/(checkout|payment)$/)?.[1]
  const showtime = pathname.match(/^\/showtimes\/([^/]+)\/booking$/)?.[1]
  const initialBranch = pathname.startsWith('/showtimes') ? new URLSearchParams(search).get('branch_id') || '' : ''
  const context = [initialBranch, showtime, checkout, pathname.startsWith('/admin')].join('|')

  return <>
    {!open && <button type="button" aria-label="Mở trợ lý HQ Cinema" onClick={() => { setStarted(true); setOpen(true) }}
      className="fixed bottom-5 right-5 z-50 grid place-items-center w-14 h-14 bg-red-700 hover:bg-red-800 text-white rounded-full shadow-xl">
      <FaRobot size={24} />
    </button>}
    {started && <section aria-label="Trợ lý HQ Cinema" onKeyDown={e => { if (e.key === 'Escape') setOpen(false) }}
      className={(open ? 'flex' : 'hidden') + ' fixed bottom-3 right-3 sm:bottom-5 sm:right-5 z-[60] flex-col bg-white text-slate-900 border border-slate-200 shadow-2xl rounded-2xl overflow-hidden'}
      style={{ width: 'min(410px, calc(100vw - 24px))', height: 'min(620px, calc(100dvh - 40px))' }}>
      <ChatSession key={context} initialBranch={initialBranch} showtime={showtime} checkout={checkout} close={() => setOpen(false)} />
    </section>}
  </>
}
