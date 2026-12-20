import { act } from 'react'
import { createRoot } from 'react-dom/client'
import apiClient from '../../services/apiClient'
import PaymentMethods from './PaymentMethods'

jest.mock('../../services/apiClient', () => ({ get: jest.fn() }))
jest.mock('ethers', () => ({}))

const booking = { id: '12000000-abcd-4000-8000-000000000001', branch_id: 'b', total_amount: 57000 }
const transfer = { account: '0002345', bank: 'MBBank', description: 'QH12000000ABCD40008000000000000001' }
function reply(fields) {
  return { data: { success: true, data: {
    booking_id: booking.id, branch_id: 'b', status: 'PENDING', amount: 57000, ...fields,
  } } }
}

let root, container
beforeEach(() => {
  global.IS_REACT_ACT_ENVIRONMENT = true
  jest.useFakeTimers()
  apiClient.get.mockReset()
  container = document.createElement('div')
  root = createRoot(container)
})

afterEach(() => {
  act(() => root.unmount())
  jest.useRealTimers()
  delete global.IS_REACT_ACT_ENVIRONMENT
})

test('no QR before configuration, then removes it on review and confirms only after completion', async () => {
  const success = jest.fn()
  apiClient.get.mockResolvedValueOnce(reply({}))
    .mockResolvedValueOnce(reply({ bank_transfer: transfer }))
    .mockResolvedValueOnce(reply({ review_required: true }))
    .mockResolvedValueOnce(reply({ status: 'COMPLETED' }))
  await act(async () => root.render(<PaymentMethods booking={booking} onPaymentSuccess={success} />))
  expect(container.querySelector('img')).toBeNull()
  await act(async () => { jest.advanceTimersByTime(3000) })
  expect(container.querySelector('img').src).toContain('acc=0002345')
  expect(container.textContent).toContain(transfer.description)
  await act(async () => { jest.advanceTimersByTime(3000) })
  expect(container.querySelector('img')).toBeNull()
  expect(container.textContent).toContain('đối soát')
  expect(success).not.toHaveBeenCalled()
  await act(async () => { jest.advanceTimersByTime(3000) })
  await act(async () => { jest.advanceTimersByTime(1500) })
  expect(success).toHaveBeenCalledTimes(1)
  expect(container.querySelector('img')).toBeNull()
})

test('cash stays available and the counter uses the same transfer instructions', async () => {
  apiClient.get.mockResolvedValue(reply({ bank_transfer: transfer }))
  const view = expired => <PaymentMethods booking={booking} isBoxOffice holdExpired={expired} />
  await act(async () => root.render(view(false)))
  expect(container.textContent).toContain('Đã nhận tiền mặt')
  expect(apiClient.get).not.toHaveBeenCalled()
  await act(async () => Array.from(container.querySelectorAll('button')).find(b => b.textContent.includes('Chuyển khoản')).click())
  expect(container.querySelector('img').src).toContain('acc=0002345')
  await act(async () => root.render(view(true)))
  expect(container.querySelector('img')).toBeNull()
})
