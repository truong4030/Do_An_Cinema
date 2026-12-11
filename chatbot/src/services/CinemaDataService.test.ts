import type { ActiveCatalogItem } from '../types/catalogItem'
import { buildCinemaContext } from './CinemaDataService'

describe('buildCinemaContext', () => {
    it('includes live showtimes, base prices, seat pricing, and active catalog data', () => {
        const context = buildCinemaContext(
            [
                {
                    title: 'Phim kiểm thử',
                    starts_at: '12/12/2026 19:30',
                    room_number: 2,
                    format: '2D',
                    base_price: '80000',
                },
            ],
            [
                {
                    item_type: 'combo',
                    name: 'Combo đôi',
                    description: 'Một bắp và hai nước',
                    price: 120000,
                } satisfies ActiveCatalogItem,
            ],
            'thứ Sáu, 11 tháng 12, 2026',
        )

        expect(context).toContain('Phim kiểm thử')
        expect(context).toContain('12/12/2026 19:30')
        expect(context).toContain('80.000 VNĐ')
        expect(context).toContain('ghế VIP = giá cơ bản × 1,5')
        expect(context).toContain('Combo đôi')
        expect(context).toContain('120.000 VNĐ')
    })

    it('clearly reports when no upcoming showtimes or active catalog items exist', () => {
        const context = buildCinemaContext([], [], 'thứ Sáu, 11 tháng 12, 2026')

        expect(context).toContain('Hiện không có lịch chiếu sắp tới')
        expect(context).toContain('Chưa có combo hoặc dịch vụ nào')
    })
})
