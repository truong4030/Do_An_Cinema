import type { PoolClient } from 'pg'
import type { Filters } from './report-filters'

export const revenueReports = [
    'total',
    'time',
    'by-branch',
    'by-movie',
    'by-showtime',
    'by-room',
    'by-genre',
    'by-channel',
    'by-method',
    'by-voucher',
    'by-product',
] as const
type RevenueReport = (typeof revenueReports)[number]
export type Report = RevenueReport | 'occupancy' | 'inventory' | 'branches'

// Phase 7A guarantees a unique payment per booking and records updated_at on
// settlement. Older completed rows may only have payment_date. Amounts below
// stay numeric until the aggregate is serialized for the existing dashboard.
const paid = `
    SELECT b.id, x.branch_id, b.showtime_id, st.movie_id, st.room_id,
           b.booking_type, p.payment_method, b.voucher_code,
           coalesce(p.updated_at, p.payment_date) AS settled_at,
           p.amount, b.concession_amount AS food, b.discount_amount::numeric AS discount
    FROM cinema_booking_branches x
    JOIN bookings b ON b.id = x.booking_id
    JOIN payments p ON p.booking_id = b.id
    JOIN showtimes st ON st.id = b.showtime_id
    JOIN rooms r ON r.id = st.room_id AND r.branch_id = x.branch_id
    WHERE x.branch_id = ANY($1::text[])
      AND b.status = 'CONFIRMED' AND p.status = 'COMPLETED'
      AND p.amount = b.total_amount AND p.amount > 0
      AND b.concession_amount BETWEEN 0 AND p.amount AND b.discount_amount >= 0
      AND (b.original_amount IS NULL OR
           b.original_amount::numeric - b.discount_amount::numeric + b.concession_amount = p.amount)`

const metrics = `
    count(s.id)::int AS total_bookings,
    coalesce(sum(s.ticket_count),0)::int AS total_tickets,
    coalesce(sum(s.amount - s.food + s.discount),0)::float8 AS gross_ticket_revenue,
    coalesce(sum(s.discount),0)::float8 AS voucher_discount,
    coalesce(sum(s.amount - s.food),0)::float8 AS ticket_revenue,
    coalesce(sum(s.food),0)::float8 AS concession_revenue,
    coalesce(sum(s.amount),0)::float8 AS total_revenue,
    coalesce(round(avg(s.amount),2),0)::float8 AS avg_booking_value,
    coalesce(round(sum(s.amount - s.food)/nullif(sum(s.ticket_count),0),2),0)::float8 AS avg_ticket_price,
    count(s.id) FILTER (WHERE s.discount > 0)::int AS voucher_bookings`

// by-showtime uses the payment window for money but counts all sold seats
// for occupancy, including seats sold on an earlier day.
const showtimeFields = `
    st.id AS showtime_id, st.movie_id, m.title AS movie_title,
    c.id AS branch_id, c.code AS branch_code, c.name AS branch_name,
    r.id AS room_id, r.room_number::text AS room_number,
    to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD') AS showtime_date,
    to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','HH24:MI') AS showtime_time,
    seats.sold_seats, seats.sellable_seats,
    coalesce(round(100.0 * seats.sold_seats / nullif(seats.sellable_seats,0),2),0)::float8 AS occupancy_rate`

const showtimeJoins = `
    JOIN rooms r ON r.id = st.room_id
    JOIN cinema_branches c ON c.id = r.branch_id
    JOIN movies m ON m.id = st.movie_id
    CROSS JOIN LATERAL (
        SELECT count(t.seat_id)::int AS sold_seats,
               count(*) FILTER (WHERE a.status = 'AVAILABLE' OR t.seat_id IS NOT NULL)::int AS sellable_seats
        FROM seats a
        LEFT JOIN (
            SELECT t.seat_id FROM tickets t
            JOIN paid p ON p.id = t.booking_id AND p.showtime_id = t.showtime_id
            WHERE t.showtime_id = st.id AND p.branch_id = r.branch_id
        ) t ON t.seat_id = a.id
        WHERE a.room_id = r.id
    ) seats`

const revenueSql: Record<RevenueReport, string> = {
    total: `SELECT ${metrics} FROM sales s`,
    time: `SELECT to_char(date_trunc($11::text, s.settled_at AT TIME ZONE 'Asia/Ho_Chi_Minh'),
                          'YYYY-MM-DD') AS time_period, ${metrics}
           FROM sales s GROUP BY 1 ORDER BY 1 DESC`,
    'by-branch': `SELECT c.id AS branch_id, c.code AS branch_code, c.name AS branch_name, ${metrics}
                  FROM cinema_branches c LEFT JOIN sales s ON s.branch_id = c.id
                  WHERE c.id = ANY($1::text[]) GROUP BY c.id ORDER BY total_revenue DESC, c.code`,
    'by-movie': `SELECT s.movie_id, m.title AS movie_title, ${metrics}
                 FROM sales s JOIN movies m ON m.id = s.movie_id
                 GROUP BY s.movie_id, m.title ORDER BY total_revenue DESC, s.movie_id`,
    'by-room': `SELECT c.id AS branch_id, c.code AS branch_code, r.id AS room_id,
                       r.room_number::text AS room_number, ${metrics}
                FROM sales s JOIN rooms r ON r.id = s.room_id
                JOIN cinema_branches c ON c.id = s.branch_id
                GROUP BY c.id, r.id ORDER BY total_revenue DESC, c.code, r.room_number`,
    'by-showtime': `SELECT ${showtimeFields}, summary.* FROM (
                        SELECT s.showtime_id AS sale_showtime_id, ${metrics}
                        FROM sales s GROUP BY s.showtime_id
                    ) summary JOIN showtimes st ON st.id = summary.sale_showtime_id
                    ${showtimeJoins} ORDER BY total_revenue DESC, st.start_time, st.id`,
    // Attribute a multi-genre film to its first recorded genre once.
    'by-genre': `SELECT coalesce(tag.name, 'Chưa phân loại') AS genre,
                        count(DISTINCT s.movie_id)::int AS movie_count, ${metrics}
                 FROM sales s LEFT JOIN LATERAL (
                     SELECT g.name FROM movie_genres mg JOIN genres g ON g.id = mg.genre_id
                     WHERE mg.movie_id = s.movie_id ORDER BY mg.created_at, mg.genre_id LIMIT 1
                 ) tag ON true
                 GROUP BY 1 ORDER BY total_revenue DESC, genre`,
    'by-channel': `SELECT s.booking_type, ${metrics} FROM sales s
                   GROUP BY 1 ORDER BY total_revenue DESC, s.booking_type`,
    'by-method': `SELECT s.payment_method, ${metrics} FROM sales s
                  GROUP BY 1 ORDER BY total_revenue DESC, s.payment_method`,
    'by-voucher': `SELECT s.voucher_code, ${metrics} FROM sales s WHERE s.discount > 0
                   GROUP BY 1 ORDER BY voucher_discount DESC, s.voucher_code`,
    // Only this report expands an order into items. Never sum payment amounts here.
    'by-product': `SELECT i.product_id, i.name AS product_name, sum(i.quantity)::int AS quantity,
                          count(DISTINCT s.id)::int AS total_bookings,
                          sum(i.unit_price::numeric * i.quantity)::float8 AS concession_revenue
                   FROM sales s JOIN concession_order_items i ON i.booking_id = s.id
                   WHERE s.food > 0 GROUP BY i.product_id, i.name
                   ORDER BY concession_revenue DESC, i.product_id, i.name`,
}

const period = (column: 'settled_at' | 'st.start_time') => `
    ($2::date IS NULL OR ${column} >= ($2::date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh'))
    AND ($3::date IS NULL OR ${column} < (($3::date + 1)::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh'))`

export async function queryReport(
    db: PoolClient,
    report: Exclude<Report, 'branches'>,
    ids: string[],
    f: Filters,
) {
    if (report === 'inventory') {
        const { rows } = await db.query(
            `
            SELECT c.id AS branch_id, c.code AS branch_code, i.id AS product_id, i.name AS product_name,
                   i.category, i.price::float8 AS price, i.stock, i.active
            FROM cinema_concession_inventory i JOIN cinema_branches c ON c.id = i.branch_id
            WHERE i.branch_id = ANY($1::text[]) ORDER BY c.code, i.name, i.id LIMIT $2 OFFSET $3`,
            [ids, f.limit, f.offset],
        )
        return rows
    }
    const params = [ids, f.start, f.end, f.movie, f.showtime, f.room]
    if (report === 'occupancy') {
        const { rows } = await db.query(
            `
            WITH paid AS (${paid})
            SELECT ${showtimeFields} FROM showtimes st ${showtimeJoins}
            WHERE r.branch_id = ANY($1::text[]) AND st.status NOT IN ('PREPARED','CANCELED','CANCELLED')
              AND ${period('st.start_time')}
              AND ($4::text IS NULL OR st.movie_id = $4)
              AND ($5::text IS NULL OR st.id = $5)
              AND ($6::text IS NULL OR st.room_id = $6)
            ORDER BY st.start_time DESC, st.id LIMIT $7 OFFSET $8`,
            [...params, f.limit, f.offset],
        )
        return rows
    }

    // Keep one row per booking even for multiple tickets plus multiple menu items.
    const cte = `WITH paid AS NOT MATERIALIZED (${paid}), sales AS (
        SELECT p.*, (SELECT count(*) FROM tickets t
                     WHERE t.booking_id = p.id AND t.showtime_id = p.showtime_id) AS ticket_count
        FROM paid p WHERE ${period('settled_at')}
            AND ($4::text IS NULL OR p.movie_id = $4)
            AND ($5::text IS NULL OR p.showtime_id = $5)
            AND ($6::text IS NULL OR p.room_id = $6)
            AND ($7::text IS NULL OR p.booking_type = $7)
            AND ($8::text IS NULL OR p.payment_method = $8)
    )`
    params.push(f.channel, f.method)
    const sql = cte + ' ' + revenueSql[report]
    if (report === 'total') {
        const { rows } = await db.query(sql, params)
        return { ...rows[0], period_start: f.start ?? null, period_end: f.end ?? null }
    }
    const args = [...params, f.limit, f.offset]
    if (report === 'time') args.push(f.group)
    return (await db.query(sql + ' LIMIT $9 OFFSET $10', args)).rows
}
