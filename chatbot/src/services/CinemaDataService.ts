import type { Pool } from 'pg'
import { CatalogItemDatastore } from '../datastore/CatalogItemDatastore.js'
import type { ActiveCatalogItem } from '../types/catalogItem.js'

import { CinemaLookup, branchLabel, type Cinema } from './CinemaLookup.js'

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

    async getLiveContext(branch?: Cinema): Promise<string> {
        const [showtimes, catalogItems] = await Promise.all([
            branch ? new CinemaLookup(this.pool).slots(branch.id, {}, 10) : [],
            this.catalogItemDatastore.getActiveItems(branch?.id),
        ])
        const today = new Intl.DateTimeFormat('vi-VN', {
            timeZone: 'Asia/Ho_Chi_Minh',
            dateStyle: 'full',
        }).format(new Date())
        if (!branch) {
            const services = catalogItems.map(
                (item) =>
                    item.name +
                    ' · ' +
                    item.description.slice(0, 100) +
                    ' · ' +
                    Number(item.price).toLocaleString('vi-VN') +
                    ' đ',
            )
            return [
                'Chưa chọn chi nhánh. Hỏi khách chọn rạp trước khi cung cấp lịch, ghế, giá vé hoặc bỏng nước.',
                'Dịch vụ chung của hệ thống',
                ...services,
            ].join('\n')
        }
        return [
            'Chi nhánh đang chọn ' + branchLabel(branch),
            'Chỉ dùng dữ liệu của rạp này. Lịch bên dưới là một số suất gần nhất.',
            buildCinemaContext(showtimes, catalogItems, today),
        ].join('\n')
    }
}
