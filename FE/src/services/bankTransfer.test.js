import { bankTransferFor } from './bankTransfer'

const booking = { id: '12000000-abcd-4000-8000-000000000001', branch_id: 'a', total_amount: '57000.00' }
const payment = {
  booking_id: booking.id, branch_id: booking.branch_id, amount: 57000, status: 'PENDING',
  bank_transfer: { account: '00123', bank: 'MBBank', description: 'QH12000000ABCD40008000000000000001' },
}

test('all branches keep a common destination and distinct transfer descriptions', () => {
  for (const branch of ['1', '2', '3', '4']) {
    const id = booking.id.slice(0, -1) + branch
    const description = 'QH' + id.replace(/-/g, '').toUpperCase()
    const data = bankTransferFor({ ...booking, id, branch_id: branch }, {
      ...payment, booking_id: id, branch_id: branch, bank_transfer: { ...payment.bank_transfer, description },
    })
    const params = new URL(data.qrUrl).searchParams
    expect(Object.fromEntries(params)).toEqual({ acc: '00123', bank: 'MBBank', amount: '57000', des: description })
    expect(data.description).toBe(params.get('des'))
    expect(data.account).toBe(params.get('acc'))
  }
})

test('stale, unavailable or settled payment data cannot generate a QR', () => {
  expect(bankTransferFor(booking, null)).toBeNull()
  for (const change of [
    { bank_transfer: null }, { status: 'COMPLETED' }, { status: 'FAILED' },
    { booking_id: 'other' }, { branch_id: 'other' }, { review_required: true },
    { amount: 1 }, { bank_transfer: { ...payment.bank_transfer, description: 'QHWRONG' } },
  ]) {
    expect(bankTransferFor(booking, { ...payment, ...change })).toBeNull()
  }
})
