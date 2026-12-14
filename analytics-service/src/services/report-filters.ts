import { ReportError } from './report-access'

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

function invalid(key: string): never {
    throw new ReportError(400, `Tham số ${key} không hợp lệ`)
}

export function parseFilters(query: Record<string, unknown>, report: string) {
    const allowed = ['branch_id']
    if (report !== 'branches') allowed.push('limit', 'offset')
    if (report !== 'branches' && report !== 'inventory') {
        allowed.push('start_date', 'end_date', 'movie_id', 'showtime_id', 'room_id')
        if (report !== 'occupancy') allowed.push('booking_type', 'payment_method')
    }
    if (report === 'time') allowed.push('group_by')
    for (const key of Object.keys(query)) {
        if (!allowed.includes(key) || typeof query[key] !== 'string' || !query[key]) invalid(key)
    }
    const values = query as Record<string, string | undefined>
    function id(key: string) {
        const value = values[key]
        if (value !== undefined && !uuid.test(value)) invalid(key)
        return value?.toLowerCase()
    }
    function date(key: string) {
        const value = values[key]
        if (value === undefined) return
        if (!/^[1-9]\d{3}-\d\d-\d\d$/.test(value)) invalid(key)
        const parsed = new Date(value + 'T00:00:00Z')
        if (Number.isNaN(parsed.valueOf()) || parsed.toISOString().slice(0, 10) !== value)
            invalid(key)
        return value
    }
    function integer(key: string, fallback: number, min: number, max: number) {
        const value = values[key]
        if (value === undefined) return fallback
        if (!/^\d+$/.test(value) || +value < min || +value > max) invalid(key)
        return +value
    }
    const start = date('start_date')
    const end = date('end_date')
    if (start && end && start > end) invalid('end_date')
    const group = values.group_by ?? 'day'
    if (!['day', 'month', 'year'].includes(group)) invalid('group_by')
    const channel = values.booking_type
    const method = values.payment_method
    if (channel && !['ONLINE', 'OFFLINE'].includes(channel)) invalid('booking_type')
    if (method && !['CASH', 'BANK_TRANSFER'].includes(method)) invalid('payment_method')
    return {
        branch: id('branch_id'),
        movie: id('movie_id'),
        showtime: id('showtime_id'),
        room: id('room_id'),
        start,
        end,
        group,
        channel,
        method,
        limit: integer('limit', 100, 1, 1000),
        offset: integer('offset', 0, 0, 1000000),
    }
}

export type Filters = ReturnType<typeof parseFilters>
