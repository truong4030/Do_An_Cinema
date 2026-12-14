import { useState, useEffect, useCallback, useRef } from 'react'
import { cinemaService } from '../services/cinemaService'

// The primary DB, not Redis polling, determines committed holds and sold seats.
// Continue polling while seats are selected. Prevent stale requests updating a
// different showtime, and never convert a failed request into free seats.
export const useLockedSeats = (
  showtimeId, seats, selectedSeats, setSelectedSeats, enabled = true, branchId = '', pos = false
) => {
  const [snapshot,setSnapshot]=useState(null)
  const [failure,setFailure]=useState(null)
  const request=useRef(null)
  const key=showtimeId+'|'+branchId+'|'+pos
  const latest=useRef(key)
  latest.current=key
  const fetchLockedSeats=useCallback(async()=>{
    if(!showtimeId||!enabled)return
    if(request.current?.key===key)return
    const controller=new AbortController()
    request.current={key,controller}
    try{
      const data=pos?await cinemaService.posAvailability(branchId,showtimeId,controller.signal):await cinemaService.availability(showtimeId,branchId,controller.signal)
      if(controller.signal.aborted||latest.current!==key)return
      if(data.showtime_id!==showtimeId||(branchId&&data.branch_id!==branchId))throw new Error('Sai phạm vi suất chiếu')
      const blocked=new Set([...(data.locked_seat_ids||[]),...(data.booked_seat_ids||[]),...(data.unavailable_seat_ids||[])])
      setSnapshot({key,data})
      setFailure(null)
      setSelectedSeats(prev=>prev.some(s=>blocked.has(s.id))?prev.filter(s=>!blocked.has(s.id)):prev)
    }catch(err){
      if(!controller.signal.aborted&&latest.current===key)setFailure({key,message:err.response?.data?.message||'Không thể cập nhật trạng thái ghế. Vui lòng thử lại.'})
    }finally{
      if(request.current?.controller===controller)request.current=null
    }
  },[showtimeId,branchId,key,enabled,setSelectedSeats,pos])
  useEffect(()=>{
    if(!enabled||!showtimeId)return
    fetchLockedSeats()
    const timer=setInterval(fetchLockedSeats,5000)
    return ()=>{
      clearInterval(timer)
      if(request.current?.key===key){request.current.controller.abort();request.current=null}
    }
  },[enabled,showtimeId,key,fetchLockedSeats])
  const data=snapshot?.key===key?snapshot.data:null
  const locked=new Set(data?.locked_seat_ids||[])
  const booked=new Set([...(data?.booked_seat_ids||[]),...(data?.unavailable_seat_ids||[])])
  return {lockedSeats:seats.filter(s=>locked.has(s.id)),bookedSeats:seats.filter(s=>booked.has(s.id)),
    fetchLockedSeats,availabilityReady:!!data&&! (failure?.key===key),availabilityError:failure?.key===key?failure.message:''}
}
