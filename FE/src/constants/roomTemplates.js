export const ROOM_TEMPLATES = [
 {value:'STANDARD',label:'Tiêu chuẩn (Standard)',capacity:150},
 {value:'VIP',label:'VIP',capacity:80},
 {value:'IMAX',label:'IMAX',capacity:200}
]

// Mirrors the server's BuildSeatLayout. Backend remains authoritative.
export function buildSeatPreview(type,capacity){
 const n=Number(capacity)
 if(!Number.isInteger(n)||n<1||n>500||!ROOM_TEMPLATES.some(t=>t.value===type))return []
 const width={STANDARD:10,VIP:8,IMAX:14}[type]
 const counts=[]
 if(type==='IMAX'&&n===200)counts.push(...Array(12).fill(14),10,10,12)
 else for(let left=n;left>0;left-=width)counts.push(Math.min(width,left))
 return counts.flatMap((count,i)=>{
  let row=''
  for(let x=i+1;x>0;x=Math.floor((x-1)/26))row=String.fromCharCode(65+(x-1)%26)+row
  let seatType='REGULAR'
  const rows=counts.length
  if(type==='STANDARD'&&i>=Math.floor(rows*2/3))seatType='VIP'
  if(type==='VIP')seatType=i>=Math.floor(rows*8/10)?'COUPLE':i>=Math.floor(rows*3/10)?'VIP':'REGULAR'
  if(type==='IMAX')seatType=i>=Math.floor(rows*12/15)?'COUPLE':i>=Math.floor(rows*6/15)?'VIP':'REGULAR'
  return Array.from({length:count},(_,j)=>({id:row+'-'+(j+1),row_number:row,seat_number:String(j+1).padStart(2,'0'),seat_type:seatType,status:'AVAILABLE'}))
 })
}
