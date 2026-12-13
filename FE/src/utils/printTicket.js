import { formatCurrency } from './formatters'
import { concessionService, money } from '../services/concessionService'

const escapeHtml = (value) => String(value ?? '')
  .replaceAll('&', '&amp;')
  .replaceAll('<', '&lt;')
  .replaceAll('>', '&gt;')
  .replaceAll('"', '&quot;')
  .replaceAll("'", '&#039;')

export const printTicket = async (ticket, concessionOrder = null, bookingId = ticket.booking_id) => {
  const printFrame = document.createElement('iframe')
  printFrame.setAttribute('title', 'Bản in vé và bắp nước')
  printFrame.style.position = 'fixed'
  printFrame.style.left = '-10000px'
  printFrame.style.top = '0'
  printFrame.style.width = '800px'
  printFrame.style.height = '1200px'
  printFrame.style.border = '0'
  document.body.appendChild(printFrame)

  if (!concessionOrder) {
    try {
      concessionOrder = await concessionService.order(bookingId)
    } catch (error) {
      console.error('Không thể tải phiếu bắp nước để in:', error)
    }
  }

  const concessionItems = concessionOrder?.items?.map((item) => `
    <div class="info-row">
      <span class="info-label">${escapeHtml(item.quantity)} × ${escapeHtml(item.name)}</span>
      <span class="info-value">${money(item.quantity * item.unit_price)}</span>
    </div>
  `).join('') || ''

  const concessionReceipt = concessionOrder?.total > 0 ? `
    <div class="ticket-container concession-container">
      <div class="header">
        <h1>HQ Cinema</h1>
        <p>Phiếu nhận bắp nước</p>
      </div>

      ${concessionItems}

      <div class="info-row">
        <span class="info-label">Tổng tiền:</span>
        <span class="info-value total-amount">${money(concessionOrder.total)}</span>
      </div>

      <div class="pickup-code">
        <p>Mã nhận hàng</p>
        <strong>${escapeHtml(concessionOrder.pickup_code || '')}</strong>
        <span>Đưa mã này cho nhân viên tại quầy</span>
      </div>

      <div class="footer">
        <p>Phiếu này chỉ dùng để nhận bắp nước đã thanh toán</p>
        <p>Thời gian in: ${new Date().toLocaleString('vi-VN')}</p>
      </div>
    </div>
  ` : ''

  const htmlContent = `
    <!DOCTYPE html>
    <html>
      <head>
        <meta charset="UTF-8">
        <title>Vé xem phim - ${ticket.id}</title>
        <style>
          * {
            margin: 0;
            padding: 0;
            box-sizing: border-box;
          }

          body {
            font-family: Arial, sans-serif;
            padding: 20px;
            background: white;
          }

          .ticket-container {
            max-width: 400px;
            margin: 0 auto;
            background: white;
            padding: 30px;
            border: 2px solid #e5e7eb;
            border-radius: 10px;
          }

          .concession-container {
            break-before: page;
            page-break-before: always;
          }

          .pickup-code {
            margin-top: 24px;
            padding: 18px;
            border: 2px dashed #111827;
            text-align: center;
          }

          .pickup-code p {
            color: #6b7280;
            font-size: 13px;
            margin-bottom: 8px;
          }

          .pickup-code strong {
            display: block;
            font-family: 'Courier New', monospace;
            font-size: 18px;
            word-break: break-all;
            margin-bottom: 8px;
          }

          .pickup-code span {
            color: #6b7280;
            font-size: 12px;
          }

          .header {
            text-align: center;
            margin-bottom: 30px;
            border-bottom: 2px solid #e5e7eb;
            padding-bottom: 20px;
          }

          .header h1 {
            color: #2563eb;
            font-size: 28px;
            margin-bottom: 10px;
          }

          .header p {
            color: #6b7280;
            font-size: 14px;
          }

          .info-row {
            display: flex;
            justify-content: space-between;
            padding: 12px 0;
            border-bottom: 1px solid #f3f4f6;
          }

          .info-label {
            color: #6b7280;
            font-size: 14px;
            font-weight: 500;
          }

          .info-value {
            color: #111827;
            font-size: 14px;
            font-weight: 600;
            text-align: right;
            max-width: 60%;
            word-wrap: break-word;
          }

          .ticket-id {
            font-family: 'Courier New', monospace;
            color: #1d4ed8;
            font-weight: bold;
          }

          .total-amount {
            color: #059669;
            font-size: 18px;
            font-weight: bold;
          }

          .footer {
            margin-top: 30px;
            padding-top: 20px;
            border-top: 2px solid #e5e7eb;
            text-align: center;
          }

          .footer p {
            color: #6b7280;
            font-size: 12px;
            margin-bottom: 5px;
          }

          @media print {
            body {
              padding: 0;
            }
            .ticket-container {
              border: none;
            }
            .concession-container {
              break-before: page;
              page-break-before: always;
            }
          }
        </style>
      </head>
      <body>
        <div class="ticket-container">
          <div class="header">
            <h1>HQ Cinema</h1>
            <p>Vé xem phim chính thức</p>
          </div>

          <div class="info-row">
            <span class="info-label">Mã vé:</span>
            <span class="info-value ticket-id">${escapeHtml(ticket.id)}</span>
          </div>

          <div class="info-row">
            <span class="info-label">Phim:</span>
            <span class="info-value">${escapeHtml(ticket.movie_title || 'N/A')}</span>
          </div>

          <div class="info-row">
            <span class="info-label">Suất chiếu:</span>
            <span class="info-value">${escapeHtml(ticket.showtime_date)} ${escapeHtml(ticket.showtime_time)}</span>
          </div>

          <div class="info-row">
            <span class="info-label">Ghế:</span>
            <span class="info-value">${escapeHtml(ticket.seat_row)}${escapeHtml(ticket.seat_number)}</span>
          </div>

          <div class="info-row">
            <span class="info-label">Loại ghế:</span>
            <span class="info-value">${escapeHtml(ticket.seat_type || 'Standard')}</span>
          </div>

          <div class="info-row">
            <span class="info-label">Tổng tiền:</span>
            <span class="info-value total-amount">${formatCurrency(ticket.total_amount)}</span>
          </div>

          <div class="footer">
            <p>Vui lòng xuất trình vé này khi vào rạp</p>
            <p>Thời gian in: ${new Date().toLocaleString('vi-VN')}</p>
          </div>
        </div>

        ${concessionReceipt}

      </body>
    </html>
  `

  const printDocument = printFrame.contentWindow.document
  printDocument.open()
  printDocument.write(htmlContent)
  printDocument.close()

  printFrame.contentWindow.onafterprint = () => {
    printFrame.remove()
  }
  printFrame.contentWindow.focus()
  printFrame.contentWindow.setTimeout(() => {
    printFrame.contentWindow.print()
  }, 100)
}