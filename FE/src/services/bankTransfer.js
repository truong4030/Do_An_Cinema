// Only use an authorized payment snapshot for the booking currently on screen.
export function bankTransferFor(booking, payment) {
  const transfer = payment?.bank_transfer
  const amount = Number(payment?.amount)
  if (!booking?.id || payment?.booking_id !== booking.id ||
      (booking.branch_id && payment.branch_id !== booking.branch_id) ||
      payment.status !== 'PENDING' || payment.review_required ||
      !Number.isSafeInteger(amount) || amount <= 0 || amount !== Number(booking.total_amount) ||
      !transfer?.account || !transfer.bank || !/^QH[A-F0-9]{32}$/.test(transfer.description) ||
      transfer.description !== 'QH' + booking.id.replace(/-/g, '').toUpperCase()) {
    return null
  }

  const { bank, account, description } = transfer
  const query = new URLSearchParams({ acc: account, bank, amount: String(amount), des: description })
  return { bank, account, amount, description, qrUrl: `https://qr.sepay.vn/img?${query}` }
}
