import {canPrintFood,showtimeText,printTickets} from './printTicket'
import {concessionService} from '../services/concessionService'

jest.mock('../services/concessionService',()=>({
 concessionService:{logPrint:jest.fn()},
 money:n=>String(n||0)
}))
const bookingId='12345678-1234-4234-8234-123456789abc'
const branchId='00000000-0000-4000-8000-000000000002'
const pickup='87654321-4321-4321-8321-abcdef123456'
const summary={booking_id:bookingId,booking_status:'CONFIRMED',paid:true,showtime_start:'2026-12-12T08:00:00Z',room_number:1,order:{booking_id:bookingId,total:99000,status:'READY',pickup_code:pickup,items:[{name:'Combo <Couple>',quantity:1,unit_price:99000}]}}
const tickets=['12345678-1234-4234-8234-123456789abd','12345678-1234-4234-8234-123456789abe'].map((id,i)=>({id,booking_id:bookingId,branch_id:branchId,movie_title:'Phim',seat_row:'B',seat_number:i+2,seat_type:'REGULAR'}))
test('uses Vietnam local time rather than adding an offset to formatted strings',()=>{
 expect(showtimeText(summary)).toContain('15:00')
})
test('only paid and unredeemed food orders may be printed',()=>{
 expect(canPrintFood(summary)).toBe(true)
 for(const status of ['RESERVED','COLLECTED','CANCELLED'])expect(canPrintFood({...summary,order:{...summary.order,status}})).toBe(false)
 expect(canPrintFood({...summary,paid:false})).toBe(false)
 expect(canPrintFood({...summary,booking_status:'PENDING'})).toBe(false)
})
test('backend rejection prevents creating an iframe',async()=>{
 concessionService.logPrint.mockRejectedValueOnce(new Error('blocked'))
 const spy=jest.spyOn(document,'createElement')
 try{
  await expect(printTickets(tickets,bookingId,'ALL')).rejects.toThrow('blocked')
  expect(concessionService.logPrint).toHaveBeenCalledWith(bookingId,tickets.map(t=>t.id),'ALL',branchId)
  expect(spy).not.toHaveBeenCalledWith('iframe')
 }finally{spy.mockRestore()}
})
test('cross-booking ticket cannot be included in a print request',async()=>{
 concessionService.logPrint.mockClear()
 await expect(printTickets([{...tickets[0],booking_id:'other'}],bookingId,'ALL')).rejects.toThrow()
 expect(concessionService.logPrint).not.toHaveBeenCalled()
})

test('tickets from different branches cannot share a print request',async()=>{
 concessionService.logPrint.mockClear()
 const other={...tickets[1],branch_id:'00000000-0000-4000-8000-000000000001'}
 await expect(printTickets([tickets[0],other],bookingId,'ALL')).rejects.toThrow('Danh sách vé không hợp lệ')
 expect(concessionService.logPrint).not.toHaveBeenCalled()
})
