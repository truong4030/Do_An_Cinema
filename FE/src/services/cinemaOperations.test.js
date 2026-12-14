import apiClient from './apiClient'
import { branchPath, operationsFor, inVietnam, vietnamTime } from './cinemaOperations'

jest.mock('./apiClient', () => jest.fn())
jest.mock('./roomApi', () => ({roomService:{}}))
jest.mock('./showtimeApi', () => ({showtimeService:{}}))
jest.mock('./seatApi', () => ({seatService:{getSeatStatuses:()=>[{value:'OCCUPIED'},{value:'BLOCKED'}]}}))

beforeEach(()=>{
  apiClient.mockReset()
  apiClient.mockResolvedValue({data:{data:{id:'saved'}}})
})

test('links retain the room and replace the previous branch exactly once', () => {
  expect(branchPath('/admin/seats?branch_id=first&roomId=1','second'))
    .toBe('/admin/seats?branch_id=second&roomId=1')
  expect(()=>operationsFor('')).toThrow()
})

test('operations use the selected branch even if another page is initialized', async () => {
  const a=operationsFor('one')
  const b=operationsFor('two')
  await a.roomService.createRoom({room_number:3})
  await b.seatService.updateSeatStatus('s','BLOCKED')
  await a.showtimeService.cancel('t')
  await b.showtimeService.options()
  expect(apiClient.mock.calls.map(([req])=>req.method+' '+req.url)).toEqual([
    'post /admin/cinemas/operations/one/rooms',
    'patch /admin/cinemas/operations/two/seats/s/status',
    'delete /admin/cinemas/operations/one/showtimes/t',
    'get /admin/cinemas/operations/two/showtimes/options'
  ])
  expect(b.seatService.getSeatStatuses()).toEqual([{value:'BLOCKED'}])
})

test('midnight is interpreted in Vietnam regardless of browser zone', () => {
  expect(inVietnam('2027-01-01T00:15').toISOString()).toEqual('2026-12-31T17:15:00.000Z')
  expect(vietnamTime('2026-12-31T17:15:00Z')).toEqual('2027-01-01T00:15')
})

test('a room selector loads every page for the selected branch', async () => {
  for (const id of ['a','b']) apiClient.mockResolvedValueOnce({data:{data:{data:[{id}],paging:{total_pages:2}}}})
  const result=await operationsFor('test').roomService.allRooms()
  expect(result.data.data.map(r=>r.id)).toEqual(['a','b'])
  expect(apiClient.mock.calls[1][0].params.page).toBe(2)
})
