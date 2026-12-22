import {canOpen, changeGrants, landing} from './permissionService'
jest.mock('./apiClient',()=>({}))

const rules = [
  {code:'permission_manage',locked:true,requires:[]},
  {code:'ticket_view',requires:[]},
  {code:'ticket_issue',requires:['ticket_view']},
  {code:'payment_process',requires:[]},
  {code:'pos_sell',requires:['ticket_view','payment_process']},
  {code:'concession_sell',requires:['pos_sell']},
]
test('admin navigation follows grants including nested routes',()=>{
  const person = {role:'admin',permissions:['room_view','ticket_view']}
  expect(canOpen('/admin/rooms',person)).toBe(true)
  expect(canOpen('/admin/rooms/42/edit',person)).toBe(false)
  expect(canOpen('/admin/box-office/payment/123',person)).toBe(false)
  expect(canOpen('/admin/ticket-search',person)).toBe(true)
  expect(canOpen('/admin/movies',person)).toBe(false)
  expect(canOpen('/admin/not-defined',person)).toBe(false)
})
test('grant dependencies cascade and cannot remove locked grants',()=>{
  const initial=['permission_manage']
  const sales=changeGrants(rules,initial,['concession_sell'],true)
  expect(sales).toEqual(['concession_sell','payment_process','permission_manage','pos_sell','ticket_view'])
  expect(changeGrants(rules,sales,['permission_manage','ticket_view'],false)).toEqual(['payment_process','permission_manage'])
  expect(initial).toEqual(['permission_manage'])
})
test('can sell without first print and can print without sale',()=>{
  const perms=rules.map(r=>r.code)
  expect(changeGrants(rules,perms,['ticket_issue'],false)).toContain('pos_sell')
  expect(changeGrants(rules,perms,['payment_process'],false)).toContain('ticket_issue')
})
test('cashier without a site has no landing page',()=>{
  expect(landing({role:'ticket_staff',permissions:[]})).toBeUndefined()
  expect(landing({role:'ticket_staff',permissions:['ticket_view']})).toBe('/admin/ticket-search')
})
