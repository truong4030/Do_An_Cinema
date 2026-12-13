import {buildSeatPreview,ROOM_TEMPLATES} from './roomTemplates'
test.each([['STANDARD',150,100,50,0],['VIP',80,24,40,16],['IMAX',200,84,84,32]])('%s template has correct counts',(type,n,r,v,c)=>{
 const seats=buildSeatPreview(type,n)
 expect(seats).toHaveLength(n)
 expect(seats.filter(s=>s.seat_type==='REGULAR')).toHaveLength(r)
 expect(seats.filter(s=>s.seat_type==='VIP')).toHaveLength(v)
 expect(seats.filter(s=>s.seat_type==='COUPLE')).toHaveLength(c)
})
test('all supported capacities have unique positions',()=>{
 for(const {value} of ROOM_TEMPLATES)for(let n=1;n<=500;n++){
  const seats=buildSeatPreview(value,n)
  expect(seats).toHaveLength(n)
  expect(new Set(seats.map(s=>s.id)).size).toBe(n)
 }
})
test('invalid configuration has no preview',()=>{
 for(const n of [0,501,1.5,'abc'])expect(buildSeatPreview('VIP',n)).toHaveLength(0)
 expect(buildSeatPreview('UNKNOWN',80)).toHaveLength(0)
})
