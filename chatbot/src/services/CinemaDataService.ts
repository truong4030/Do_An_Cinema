import type { Pool } from 'pg'
import { CatalogItemDatastore } from '../datastore/CatalogItemDatastore.js'
import type { ActiveCatalogItem } from '../types/catalogItem.js'

interface ShowtimeRow {
    title: string
    starts_at: string
    room_number: number
    format: string
    base_price: string
}

export function buildCinemaContext(
    showtimes: ShowtimeRow[],
    catalogItems: ActiveCatalogItem[],
    today: string,
): string {
    const showtimeContext = showtimes.length
        ? showtimes
              .map((showtime) => {
                  const basePrice = Number(showtime.base_price).toLocaleString('vi-VN')
                  return `- ${showtime.title}; ${showtime.starts_at}; phòng ${showtime.room_number}; ${showtime.format}; giá ghế thường ${basePrice} VNĐ`
              })
              .join('\n')
        : 'Hiện không có lịch chiếu sắp tới trong 7 ngày tiếp theo.'

    const catalogContext = catalogItems.length
        ? catalogItems
              .map((item) => {
                  const type = item.item_type === 'combo' ? 'Combo' : 'Dịch vụ'
                  const price = Number(item.price).toLocaleString('vi-VN')
                  const description = item.description.slice(0, 100)
                  return `- ${type}: ${item.name}; ${description}; ${price} VNĐ`
              })
              .join('\n')
        : 'Chưa có combo hoặc dịch vụ nào được khai báo đang hoạt động.'

    return `DỮ LIỆU TRỰC TIẾP TỪ HỆ THỐNG (cập nhật lúc trả lời)
Ngày hiện tại tại Việt Nam: ${today}
Lịch chiếu trong 7 ngày tới:
${showtimeContext}

Combo và dịch vụ đang hoạt động:
${catalogContext}

Giá ghế theo loại: ghế thường = giá cơ bản; ghế VIP = giá cơ bản × 1,5; ghế đôi = giá cơ bản × 2,5. Giá vé thực tế phụ thuộc lịch chiếu và loại ghế.`
}

export class CinemaDataService {
    private catalogItemDatastore: CatalogItemDatastore

    constructor(private pool: Pool) {
        this.catalogItemDatastore = new CatalogItemDatastore(pool)
    }

    async getLiveContext(): Promise<string> {
        const [showtimes, catalogItems] = await Promise.all([
            this.pool.query<ShowtimeRow>(`
                SELECT
                    m.title,
                    TO_CHAR(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh', 'DD/MM/YYYY HH24:MI') AS starts_at,
                    r.room_number,
                    st.format,
                    st.base_price::text AS base_price
                FROM showtimes st
                JOIN movies m ON m.id = st.movie_id
                JOIN rooms r ON r.id = st.room_id
                JOIN cinema_room_branches rb ON rb.room_id=r.id
                JOIN cinema_branches cb ON cb.id=rb.branch_id
                WHERE cb.id='00000000-0000-4000-8000-000000000001'
                    AND cb.status='ACTIVE' AND r.status='ACTIVE'
                    AND st.status = 'SCHEDULED'
                    AND st.start_time > NOW()
                    AND st.start_time < NOW() + INTERVAL '7 days'
                ORDER BY st.start_time ASC
                LIMIT 30
            `),
            this.catalogItemDatastore.getActiveItems(),
        ])

        const today = new Intl.DateTimeFormat('vi-VN', {
            timeZone: 'Asia/Ho_Chi_Minh',
            dateStyle: 'full',
        }).format(new Date())

        return buildCinemaContext(showtimes.rows, catalogItems, today)
    }
}
