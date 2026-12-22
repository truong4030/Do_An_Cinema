import axios from 'axios'
import type { Pool } from 'pg'
import { branchLabel, type Cinema } from './CinemaLookup.js'

interface Voucher {
    id: string
    branch_scope?: string
    branch_names?: string
    code: string
    name: string
    discount_type: string
    discount_value: number
    max_discount: number
    min_order_amount: number
    min_ticket_quantity: number
    target_type: string
    total_quantity: number
    claimed_quantity: number
    end_at: string
    claim_status?: string
    discount_amount?: number
    reason?: string
}

const normalize = (text: string) =>
    text
        .toLowerCase()
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .replace(/đ/g, 'd')
const vnd = (amount: number) => new Intl.NumberFormat('vi-VN').format(amount) + 'đ'
export const isVoucherQuestion = (question: string) =>
    /voucher|coupon|ma giam|giam gia|uu dai|khuyen mai|ma nao|ma phu hop|ma tot nhat/.test(
        normalize(question),
    )

export const isWalletQuestion = (text: string) =>
    /cua toi|cua minh|da luu|da nhan|\bkho\b|sap het han|tot nhat|phu hop/.test(normalize(text))

const description = (v: Voucher) =>
    v.code +
    ': giảm ' +
    (v.discount_type === 'PERCENTAGE' ? v.discount_value + '%' : vnd(v.discount_value)) +
    (v.max_discount ? ', tối đa ' + vnd(v.max_discount) : '') +
    ', đơn từ ' +
    vnd(v.min_order_amount) +
    ', tối thiểu ' +
    v.min_ticket_quantity +
    ' vé' +
    (v.target_type === 'NEW_CUSTOMER' ? ', dành cho đơn đầu tiên' : '') +
    ', phạm vi: ' +
    (v.branch_scope === 'SELECTED' ? v.branch_names || 'chi nhánh được chọn' : 'toàn hệ thống') +
    ', hết hạn ' +
    new Date(v.end_at).toLocaleString('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh' })

// Live, read-only answers. Personal data is not persisted in the shared RAG cache
// and the original token is forwarded only to the trusted voucher service.
export async function adviseVoucher(
    question: string,
    pool: Pool,
    branch: Cinema,
    authorization?: string,
    bookingId?: string,
): Promise<string> {
    const base = process.env.VOUCHER_SERVICE_URL || 'http://localhost:8090'
    const q = normalize(question)
    const headers = authorization?.startsWith('Bearer ') ? { Authorization: authorization } : {}
    try {
        if (bookingId && authorization) {
            const response = await axios.get(
                base + '/api/v1/bookings/' + encodeURIComponent(bookingId) + '/checkout',
                { headers, timeout: 5000, maxRedirects: 0 },
            )
            const { booking, vouchers } = response.data.data as {
                booking: {
                    branch_id: string
                    original_amount: number
                    concession_amount?: number
                    branch_name?: string
                    status: string
                    checkout_status: string
                    total_amount: number
                    expires_at: string
                    voucher_code: string
                }
                vouchers: Voucher[]
            }
            if (booking.branch_id !== branch.id)
                return 'Rạp không khớp với đơn. Bạn hãy mở lại trang xác nhận.'
            if (booking.status !== 'PENDING' || Date.parse(booking.expires_at) <= Date.now())
                return 'Đơn đặt vé này không còn chờ thanh toán. Bạn vui lòng chọn lại suất chiếu.'
            if (booking.checkout_status === 'CONFIRMED')
                return (
                    'Đơn hàng đã được chốt' +
                    (booking.voucher_code ? ' với mã ' + booking.voucher_code : '') +
                    ', số tiền phải trả là ' +
                    vnd(booking.total_amount) +
                    '.'
                )
            const eligible = vouchers
                .filter((v) => !v.reason && (v.discount_amount || 0) > 0)
                .sort((a, b) => (b.discount_amount || 0) - (a.discount_amount || 0))
            const specific = vouchers.find((v) => q.includes(normalize(v.code)))
            if (specific?.reason)
                return specific.code + ' chưa áp dụng được: ' + specific.reason + '.'
            if (specific?.discount_amount)
                return (
                    description({ ...specific, branch_names: branchLabel(branch) }) +
                    '. Đơn này giảm ' +
                    vnd(specific.discount_amount) +
                    '.'
                )
            const best = eligible[0]
            if (!best)
                return 'Bạn chưa có voucher hợp lệ cho đơn này. Bạn có thể xem các ưu đãi tại trang Ưu đãi hoặc tiếp tục không dùng voucher.'
            const saving = best.discount_amount || 0
            return (
                'Voucher tốt nhất trong kho của bạn là ' +
                best.code +
                ', giảm ' +
                vnd(saving) +
                '. Số tiền dự kiến phải trả: ' +
                vnd(booking.original_amount - saving + (booking.concession_amount || 0)) +
                '. Chi nhánh: ' +
                (booking.branch_name || 'theo đơn đặt vé') +
                '. Bạn có thể tự chọn mã tại trang xác nhận đơn. Kết quả sẽ được kiểm tra lại khi xác nhận.'
            )
        }
        const personal = isWalletQuestion(q)
        if (personal && !authorization) return 'Bạn cần đăng nhập để tôi kiểm tra voucher cá nhân.'
        const response = await axios.get(
            base + (personal ? '/api/v1/vouchers/me' : '/api/v1/vouchers'),
            { headers: personal ? headers : {}, timeout: 5000, maxRedirects: 0 },
        )
        let vouchers = response.data.data as Voucher[]
        vouchers = vouchers.filter((v) =>
            personal ? v.claim_status === 'AVAILABLE' : v.claimed_quantity < v.total_quantity,
        )
        // Public and wallet payloads contain display names, not authoritative branch IDs.
        const { rows } = await pool.query<{ id: string }>(
            `
            SELECT v.id FROM vouchers v
            JOIN cinema_branches c ON c.id=$1 AND c.status='ACTIVE'
            WHERE v.id=ANY($2::text[]) AND v.status='ACTIVE' AND now()>=v.start_at AND now()<v.end_at
              AND (NOT EXISTS (SELECT 1 FROM voucher_branches x WHERE x.voucher_id=v.id)
                   OR EXISTS (SELECT 1 FROM voucher_branches x WHERE x.voucher_id=v.id AND x.branch_id=c.id))
        `,
            [branch.id, vouchers.map((v) => v.id)],
        )
        const eligibleIds = new Set(rows.map((row) => row.id))
        const asked = vouchers.find((v) => q.includes(normalize(v.code)))
        if (asked && !eligibleIds.has(asked.id)) return asked.code + ' không áp dụng tại rạp này.'
        vouchers = vouchers
            .filter((v) => eligibleIds.has(v.id))
            .map((v) => ({ ...v, branch_names: branchLabel(branch) }))
        if (/sap het han/.test(q))
            vouchers = vouchers.filter((v) => Date.parse(v.end_at) - Date.now() <= 48 * 3600000)
        const specific = vouchers.find((v) => q.includes(normalize(v.code)))
        if (specific) return description(specific) + '.'
        if (!vouchers.length)
            return personal
                ? 'Bạn không có voucher phù hợp trong kho.'
                : 'Hiện không có voucher còn lượt nhận.'
        return (
            (personal
                ? 'Voucher khả dụng trong tài khoản của bạn:'
                : 'Các ưu đãi đang phát hành:') +
            '\n' +
            vouchers
                .slice(0, 8)
                .map((v) => '• ' + description(v))
                .join('\n') +
            '\nBạn có thể xem chi tiết tại ' +
            (personal ? 'Voucher của tôi.' : 'trang Ưu đãi.')
        )
    } catch (error) {
        if (axios.isAxiosError(error) && [401, 403, 404].includes(error.response?.status || 0))
            return 'Không thể truy cập voucher hoặc đơn đặt vé này. Vui lòng kiểm tra đăng nhập.'
        return 'Dịch vụ ưu đãi đang bận. Tôi chưa thể xác nhận mã giảm giá, vui lòng thử lại sau.'
    }
}
