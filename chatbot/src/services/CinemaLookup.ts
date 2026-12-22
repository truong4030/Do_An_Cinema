import type { Pool } from 'pg'

export interface Cinema {
    id: string
    code: string
    name: string
    address: string
    city: string
    phone: string
    status: string
}

export interface Slot {
    id: string
    movie_id: string
    title: string
    starts_at: string
    room_number: number
    format: string
    base_price: string
    remaining: number
    regular: number
    vip: number
    couple: number
}

export interface Filters {
    date?: string
    time?: string
    period?: string
    movieId?: string
    showtimeId?: string
}

export function fold(s: string) {
    return s
        .toLowerCase()
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .replace(/đ/g, 'd')
        .replace(/[^a-z0-9]+/g, ' ')
        .trim()
}

export const money = (n: number) => n.toLocaleString('vi-VN', { maximumFractionDigits: 2 }) + ' đ'
export const branchLabel = (b: Cinema) => b.code + ' – ' + b.name

// Never use a display name as an authorization or stock key.
export function mentionedBranches(question: string, branches: Cinema[]) {
    const q = ' ' + fold(question).replace(/\bhq\s+(\d+)\b/g, 'hq$1') + ' '
    const codes = q.match(/\bhq\d+\b/g) || []
    const matches = branches.filter((b) => {
        const name = fold(b.name).replace(/^hq cinema /, '')
        return (
            q.includes(' ' + fold(b.code) + ' ') ||
            (name.length >= 4 && q.includes(' ' + name + ' '))
        )
    })
    const unknown = codes.some((code) => !branches.some((b) => fold(b.code) === code))
    if (matches.length || unknown) return { matches, unknown }
    const cities = branches.filter(
        (b) => b.status === 'ACTIVE' && b.city && q.includes(' ' + fold(b.city) + ' '),
    )
    return { matches: cities, unknown: false }
}

export function calendar(question: string, now = new Date()) {
    const today = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Ho_Chi_Minh' }).format(now)
    const q = fold(question)
    const iso = question.match(/\b(\d{4})-(\d{1,2})-(\d{1,2})\b/)
    const local = question.match(/\b(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}))?\b/)
    const clock = question
        .toLowerCase()
        .match(/\b(\d{1,2})\s*(?:h|giờ|gio|:)(?![a-zà-ỹ])\s*(\d{1,2})?(?!\d)/)
    let date: string | undefined
    let time: string | undefined
    if (local || iso) {
        const [year, month, day] = iso
            ? iso.slice(1)
            : [local![3] || today.slice(0, 4), local![2], local![1]]
        date = [year, month.padStart(2, '0'), day.padStart(2, '0')].join('-')
        const check = new Date(date)
        if (!Number.isFinite(check.getTime()) || check.toISOString().slice(0, 10) !== date)
            return { error: 'Ngày chưa hợp lệ. Bạn hãy nhập ngày theo dạng 20/12/2026.' }
    } else if (/\b(hom nay|toi nay|chieu nay|sang nay|mai|ngay kia|ngay mot)\b/.test(q)) {
        const d = new Date(today)
        d.setUTCDate(
            d.getUTCDate() + (/\bngay (kia|mot)\b/.test(q) ? 2 : /\bmai\b/.test(q) ? 1 : 0),
        )
        date = d.toISOString().slice(0, 10)
    }
    if (clock) {
        let hour = Number(clock[1])
        const minute = Number(clock[2] || 0)
        if (hour > 23 || minute > 59)
            return { error: 'Giờ chiếu chưa hợp lệ. Bạn hãy nhập giờ như 19:30.' }
        if (hour < 12 && /(?:tối|chiều nay|\b\d+\s*h\s*(?:toi|chieu)\b)/i.test(question)) hour += 12
        time = String(hour).padStart(2, '0') + ':' + String(minute).padStart(2, '0')
    }
    const period = time
        ? undefined
        : /\b(buoi toi|toi nay|toi mai)\b/.test(q)
          ? 'evening'
          : /\b(buoi sang|sang nay|sang mai)\b/.test(q)
            ? 'morning'
            : /\b(buoi chieu|chieu nay|chieu mai)\b/.test(q)
              ? 'afternoon'
              : undefined
    return { date, time, period }
}

// Match cinema-service/sales_read.go. A pending claim blocks resale until the
// cancellation commits. Never return a booking ID, seat owner or lock owner.
const sale = `
    FROM showtimes st
    JOIN movies m ON m.id = st.movie_id
    JOIN rooms r ON r.id = st.room_id
    JOIN cinema_room_branches rb ON rb.room_id = r.id AND rb.branch_id = r.branch_id
    JOIN cinema_branches b ON b.id = r.branch_id AND b.status = 'ACTIVE'
    WHERE ($1::text IS NULL OR b.id = $1) AND r.status = 'ACTIVE' AND st.status = 'SCHEDULED'
      AND st.base_price > 0 AND st.start_time > now()`

export class CinemaLookup {
    constructor(private pool: Pool) {}

    async branches() {
        // Inactive names are matched only to prevent a silent fallback to another venue.
        return (
            await this.pool.query<Cinema>(`
            SELECT id, code, name, status, city,
                   CASE WHEN status='ACTIVE' THEN address ELSE '' END AS address,
                   CASE WHEN status='ACTIVE' THEN phone ELSE '' END AS phone
            FROM cinema_branches ORDER BY code`)
        ).rows
    }

    async branchForShow(showtimeId: string) {
        return (
            await this.pool.query<{ id: string }>('SELECT b.id ' + sale + ' AND st.id=$2', [
                null,
                showtimeId,
            ])
        ).rows[0]?.id
    }

    async titles(branchId?: string) {
        return (
            await this.pool.query<{ id: string; title: string }>(
                'SELECT DISTINCT m.id, m.title ' + sale,
                [branchId],
            )
        ).rows
    }

    async slots(branchId: string, filters: Filters, limit = 7) {
        return (
            await this.pool.query<Slot>(
                `
            WITH selected AS (
                SELECT st.id, st.movie_id, m.title, st.room_id, r.room_number, st.format,
                       st.start_time, st.base_price
                ${sale}
                  AND ($2::date IS NULL OR (
                      st.start_time >= ($2::date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')
                      AND st.start_time < (($2::date + 1)::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')))
                  AND ($3::text IS NULL OR to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','HH24:MI')=$3)
                  AND ($7::text IS NULL OR CASE
                      WHEN extract(hour FROM st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh') < 12 THEN 'morning'
                      WHEN extract(hour FROM st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh') < 18 THEN 'afternoon'
                      ELSE 'evening' END = $7)
                  AND ($4::text IS NULL OR st.movie_id=$4)
                  AND ($5::text IS NULL OR st.id=$5)
                  AND ($2::date IS NOT NULL OR $5::text IS NOT NULL OR st.start_time < now()+interval '7 days')
                ORDER BY st.start_time, st.id LIMIT $6
            )
            SELECT st.id, st.movie_id, st.title, st.room_number, st.format, st.base_price::text,
                   to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','DD/MM/YYYY HH24:MI') AS starts_at,
                   counts.*
            FROM selected st
            CROSS JOIN LATERAL (
                SELECT count(*)::int AS remaining,
                       count(*) FILTER (WHERE s.seat_type='REGULAR')::int AS regular,
                       count(*) FILTER (WHERE s.seat_type='VIP')::int AS vip,
                       count(*) FILTER (WHERE s.seat_type='COUPLE')::int AS couple
                FROM seats s
                WHERE s.room_id=st.room_id AND s.status='AVAILABLE'
                  AND s.seat_type IN ('REGULAR','VIP','COUPLE')
                  AND NOT EXISTS (SELECT 1 FROM booking_seats bs JOIN bookings bk ON bk.id=bs.booking_id
                         WHERE bs.seat_id=s.id AND bk.showtime_id=st.id AND bk.status IN ('CONFIRMED','PENDING'))
                  AND NOT EXISTS (SELECT 1 FROM tickets t WHERE t.showtime_id=st.id AND t.seat_id=s.id)
            ) counts
            ORDER BY st.start_time, st.id`,
                [
                    branchId,
                    filters.date,
                    filters.time,
                    filters.movieId,
                    filters.showtimeId,
                    limit,
                    filters.period,
                ],
            )
        ).rows
    }

    async food(branchId: string) {
        return (
            await this.pool.query<{ name: string; price: number; category: string }>(
                `
            SELECT i.name, i.price::float8 AS price, i.category
            FROM cinema_concession_inventory i JOIN cinema_branches b ON b.id=i.branch_id
            WHERE b.id=$1 AND b.status='ACTIVE' AND i.active AND i.stock>0
            ORDER BY i.category,i.name,i.id`,
                [branchId],
            )
        ).rows
    }
}
