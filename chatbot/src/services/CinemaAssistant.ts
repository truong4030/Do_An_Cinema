import jwt from 'jsonwebtoken'
import type { Pool } from 'pg'
import { CatalogItemDatastore } from '../datastore/CatalogItemDatastore.js'
import type { CacheManager } from '../pkg/caching/index.js'
import { adviseVoucher, isVoucherQuestion, isWalletQuestion } from './VoucherAdvisor.js'
import {
    CinemaLookup,
    branchLabel,
    calendar,
    fold,
    mentionedBranches,
    money,
    type Cinema,
    type Filters,
    type Slot,
} from './CinemaLookup.js'

type Intent = 'schedule' | 'seats' | 'prices' | 'food' | 'voucher' | 'address'
interface Memory extends Filters {
    branchId?: string
    intent?: Intent
    choices?: string[]
    product?: string
    wallet?: boolean
}
export interface ChatInput {
    branch_id?: string
    showtime_id?: string
    booking_id?: string
}
export interface LiveReply {
    answer?: string
    branch?: Cinema
    choices?: { id: string; label: string; remaining: number }[]
    clearBranch?: boolean
}

function intentOf(message: string): Intent | undefined {
    const q = fold(message)
    if (isVoucherQuestion(message)) return 'voucher'
    if (
        /\b(combo|bap|bong ngo|bong nuoc|nuoc ngot|nuoc uong|nuoc gi|do uong|do an|popcorn|coca|pepsi|menu|thuc don)\b/.test(
            q,
        )
    )
        return 'food'
    if (/\b(ghe|cho trong|con cho|con ve|het ve)\b/.test(q) && !/\b(gia|bao nhieu tien)\b/.test(q))
        return 'seats'
    if (
        /\b(gia ve|ve gia|ve bao nhieu|gia ghe|gia bao nhieu|gia cua ve|bao nhieu tien|vip|ghe doi)\b/.test(
            q,
        )
    )
        return 'prices'
    if (
        /\b(lich chieu|lich phim|suat|gio chieu|chieu phim|phim gi|phim nao|phim dang|dang chieu|co chieu|may gio|dat ve|mua ve|xem phim|chieu luc|chieu ngay|xem lich|suat chieu|chieu khong|lich ngay|lich hom|co phim|phim chieu)\b/.test(
            q,
        )
    )
        return 'schedule'
    if (/\b(dia chi|o dau|hotline|dien thoai|lien he|duong di|nam o|chi duong)\b/.test(q))
        return 'address'
    return undefined
}

function details(b: Cinema) {
    return [branchLabel(b), b.address || 'Địa chỉ đang cập nhật', b.city, b.phone]
        .filter(Boolean)
        .join(' · ')
}

// Parking is a shared service. Check the current catalog before generic price
// or address rules route the question to ticket prices or cinema locations.
function parkingQuery(q: string) {
    if (!/\b(?:(?:gui|giu|do|bai) xe|gui o to)\b/.test(q)) return
    if (/\b(gia ve|lich chieu|suat chieu|combo|doi ve|hoan ve|voucher)\b/.test(q)) return
    const bike = /\bxe may\b/.test(q)
    const car = /\b(o to|oto|xe hoi)\b/.test(q)
    if (/\bxe dap\b/.test(q)) return /\bxe dap\b/
    if (bike && !car) return /\bxe may\b/
    if (car && !bike) return /\b(o to|oto|xe hoi)\b/
    return /\bxe\b|\bo to\b|\boto\b/
}

function formatSlot(slot: Slot, index: number, detailed: boolean) {
    const base = Number(slot.base_price)
    const info = `${index + 1}. ${slot.title} · ${slot.starts_at} · Phòng ${slot.room_number} · ${slot.format}`
    const free = slot.remaining ? 'Còn ' + slot.remaining + ' ghế' : 'Hiện không còn ghế trống'
    const prices = [
        slot.regular && 'Thường ' + money(base) + ' (' + slot.regular + ')',
        slot.vip && 'VIP ' + money(base * 1.5) + ' (' + slot.vip + ')',
        slot.couple && 'Đôi ' + money(base * 2.5) + ' (' + slot.couple + ')',
    ]
        .filter(Boolean)
        .join(' · ')
    return [info, free + ' · Giá cơ bản ' + money(base), detailed && prices]
        .filter(Boolean)
        .join('\n')
}

export function findFilm(message: string, titles: { id: string; title: string }[]) {
    const q = fold(message)
    const quoted = message.match(/["“]([^"”]+)["”]/)?.[1]
    const part = q.match(
        /\b(?:phim|lich chieu(?! phim)) (.+?)(?: o | tai | luc | ngay | hom | co | con | chieu | hq\d+|$)/,
    )?.[1]
    const named = titles
        .filter((m) => (' ' + q + ' ').includes(' ' + fold(m.title) + ' '))
        .sort((a, b) => b.title.length - a.title.length)[0]
    if (!quoted && named) return { id: named.id }
    if (
        !quoted &&
        (!part ||
            /^(gi|nao|dang|hom|ngay|toi|hay|sap|tai|o|chieu|co|con|trong|luc|vao|moi|hien|bay gio|tu|buoi|cua|cho|ben|gan|duoc|rap|may|theo|phong|sang|mai|nhung|tat ca|tuan|thang)\b|^hq\d|^\d|^khong$/.test(
                part,
            ))
    )
        return {}
    const query = fold(quoted || part || '')
    if (!query) return {}
    const candidates = titles.filter((m) => fold(m.title).includes(query))
    if (candidates.length === 1) return { id: candidates[0].id }
    return {
        error: candidates.length
            ? 'Có nhiều phim trùng tên. Bạn hãy nhập tên phim đầy đủ.'
            : 'Chưa tìm thấy lịch cho phim này tại rạp đang mở bán. Hãy nhắn “Lịch chiếu” để xem các phim khác.',
    }
}

export class CinemaAssistant {
    private lookup: CinemaLookup

    constructor(
        private pool: Pool,
        private cache: CacheManager,
    ) {
        this.lookup = new CinemaLookup(pool)
    }

    private async bookingBranch(id: string, authorization?: string) {
        const token = /^Bearer (\S+)$/i.exec(authorization || '')?.[1]
        if (!token || !process.env.JWT_SECRET) return
        let userId: string
        try {
            const claims = jwt.verify(token, process.env.JWT_SECRET, { algorithms: ['HS256'] })
            if (typeof claims === 'string' || typeof claims.userId !== 'string' || !claims.exp)
                return
            userId = claims.userId
        } catch {
            return
        }
        const { rows } = await this.pool.query<{ branch_id: string }>(
            `
            SELECT x.branch_id FROM bookings b JOIN cinema_booking_branches x ON x.booking_id=b.id
            JOIN users u ON u.id=b.user_id AND upper(u.status)='ACTIVE'
            WHERE b.id=$1 AND b.user_id=$2`,
            [id, userId],
        )
        return rows[0]?.branch_id
    }

    async respond(
        message: string,
        conversation: string,
        input: ChatInput,
        authorization?: string,
    ): Promise<LiveReply> {
        const key = 'cinema:conversation:v1:' + conversation
        const [branches, previous] = await Promise.all([
            this.lookup.branches(),
            this.cache.get<Memory>(key).catch(() => null),
        ])
        const active = branches.filter((b) => b.status === 'ACTIVE')
        const q = fold(message)
        const { matches, unknown } = mentionedBranches(message, branches)
        const save = async (data: Memory) => {
            // Selection only. Never store raw text, prices, stock, tokens, booking IDs or voucher answers.
            await this.cache.set(key, data, 15 * 60 * 1000).catch(() => undefined)
        }
        const pick = async (
            text: string,
            options = active,
            pending: Memory = {},
        ): Promise<LiveReply> => {
            await save(pending)
            const list = options.slice(0, 10).map(details).join('\n')
            return {
                clearBranch: true,
                answer: !active.length
                    ? 'Hiện chưa có rạp đang mở bán.'
                    : [text, list, 'Chọn rạp phía trên hoặc nhắn mã rạp để tiếp tục.'].join('\n'),
            }
        }
        if (unknown || matches.some((b) => b.status !== 'ACTIVE'))
            return pick('Rạp bạn hỏi chưa mở bán hoặc không tồn tại.')
        const direct = intentOf(message)
        const when = calendar(message)
        const productType = q.match(
            /\b(coca|pepsi|combo|popcorn|bong ngo|nuoc uong|nuoc ngot)\b/,
        )?.[1]
        const pending: Memory = {
            intent: direct,
            date: when.date,
            time: when.time,
            period: when.period,
            product: productType,
            wallet: direct === 'voucher' && isWalletQuestion(message),
        }
        if (matches.length > 1) return pick('Bạn muốn xem rạp nào?', matches, pending)
        if (
            !matches.length &&
            /\b(danh sach rap|cac rap|he thong rap|doi rap|doi chi nhanh|cac chi nhanh|nhung rap|tim rap|rap nao|may rap|rap gan|gan toi|gan nhat o dau)\b/.test(
                q,
            )
        ) {
            return pick('Các rạp đang mở bán', active, direct === 'address' ? {} : pending)
        }

        const owned = input.booking_id
            ? await this.bookingBranch(input.booking_id, authorization)
            : undefined
        if (input.booking_id && !owned)
            return { answer: 'Không thể tra cứu đơn này. Hãy kiểm tra tài khoản và mở lại đơn.' }
        const requested = matches[0]?.id || input.branch_id
        if (owned && requested && requested !== owned)
            return {
                answer: 'Bạn đang ở trang thanh toán của rạp khác. Hãy quay lại trang lịch chiếu để đổi rạp.',
            }
        const id =
            owned ||
            requested ||
            previous?.branchId ||
            (input.showtime_id ? await this.lookup.branchForShow(input.showtime_id) : undefined)
        const branch = active.find((b) => b.id === id)
        const index = q.match(/^(?:suat |chon |chon suat )?(?:so )?(\d{1,2})$/)
        const continuation =
            matches.length > 0 ||
            index ||
            when.date ||
            when.time ||
            /^(con |the )?(o day|rap nay|thi sao|con khong|con bao nhieu|bao nhieu|gia sao|gia the nao)$/.test(
                q,
            )
        const dated = when.date || when.time || when.period || when.error
        const followUp =
            dated && !['prices', 'seats'].includes(previous?.intent || '')
                ? 'schedule'
                : continuation
                  ? previous?.intent
                  : undefined
        const intent =
            (index ? 'seats' : direct) || followUp || (matches.length ? 'address' : undefined)
        if (id && !branch) return pick('Rạp đã chọn hiện không mở bán.')
        const vehicle = parkingQuery(q)
        if (vehicle) {
            const items = await new CatalogItemDatastore(this.pool).getActiveItems()
            const parking = items.filter((item) => {
                const name = fold(item.name)
                return item.item_type === 'service' &&
                    /\b(gui|giu|do|bai) (xe|o to|oto)\b/.test(name) && vehicle.test(name)
            })
            if (branch && previous?.branchId !== branch.id) await save({ branchId: branch.id })
            const answer = parking.map((item) => {
                const price = item.price === 0 ? 'miễn phí' : money(item.price)
                return [item.name + ' – ' + price, item.description].filter(Boolean).join('. ')
            }).join('\n')
            return {
                branch,
                answer: answer || 'Chưa có thông tin gửi xe phù hợp. Bạn vui lòng hỏi quầy hỗ trợ của rạp.',
            }
        }
        if (!intent) return { branch }
        if (!branch) {
            pending.intent = intent
            if (when.error && intent !== 'voucher') return pick(when.error)
            if (['schedule', 'seats', 'prices'].includes(intent)) {
                const film = findFilm(message, await this.lookup.titles())
                if (film.error) return pick(film.error)
                pending.movieId = film.id
            }
            return pick('Bạn muốn tra cứu tại chi nhánh nào?', active, pending)
        }

        const same = previous?.branchId === branch.id
        const history = same || !previous?.branchId ? previous : null
        const memory: Memory = { branchId: branch.id, intent }
        if (same && history && ['voucher', 'food', 'address'].includes(intent)) {
            Object.assign(memory, history, { intent })
        }
        const reply = async (body: string, choices?: Slot[]): Promise<LiveReply> => {
            await save(memory)
            return {
                branch,
                answer: branchLabel(branch) + '\n' + body,
                choices: choices?.map((s, i) => ({
                    id: s.id,
                    label: 'Suất ' + (i + 1) + ' · ' + s.starts_at,
                    remaining: s.remaining,
                })),
            }
        }
        if (intent === 'address') {
            await save(memory)
            return { branch, answer: details(branch) }
        }
        if (intent === 'voucher') {
            memory.wallet = direct ? isWalletQuestion(message) : previous?.wallet
            const question = memory.wallet && !direct ? 'Voucher của tôi' : message
            return reply(
                await adviseVoucher(question, this.pool, branch, authorization, input.booking_id),
            )
        }
        if (intent === 'food') {
            const food = await this.lookup.food(branch.id)
            const product =
                productType ||
                (!direct && previous?.intent === 'food' ? previous.product : undefined)
            memory.product = product
            const exact = food.filter((item) => q.includes(fold(item.name)))
            const matchesFood = exact.length
                ? exact
                : !product
                  ? food
                  : food.filter((item) => {
                        if (product === 'coca' || product === 'pepsi')
                            return fold(item.name).includes(product)
                        if (product === 'combo') return item.category === 'COMBO'
                        return item.category === (product.startsWith('nuoc') ? 'DRINK' : 'POPCORN')
                    })
            if (!matchesFood.length)
                return reply('Hiện chưa có sản phẩm phù hợp còn hàng tại rạp này.')
            return reply(
                [
                    'Bỏng nước đang bán',
                    ...matchesFood
                        .slice(0, 15)
                        .map((item) => '• ' + item.name + ' · ' + money(item.price)),
                    'Bạn có thể chọn món khi xác nhận đặt vé.',
                ].join('\n'),
            )
        }
        if (when.error) return reply(when.error)
        if (
            index &&
            (history?.choices || !input.showtime_id) &&
            !history?.choices?.[Number(index[1]) - 1]
        )
            return reply(
                'Không tìm thấy số thứ tự này. Hãy nhắn “Lịch chiếu” để xem các suất mới nhất.',
            )

        const aliases = [
            fold(branch.name),
            fold(branch.name).replace(/^hq cinema /, ''),
            fold(branch.code),
        ]
        const search = aliases
            .reduce(
                (text, alias) => (alias ? text.replace(' ' + alias + ' ', ' ') : text),
                ' ' + q + ' ',
            )
            .trim()
        const movie = findFilm(
            /["“]/.test(message) ? message : search,
            await this.lookup.titles(branch.id),
        )
        if (movie.error) return reply(movie.error)
        const fresh = direct === 'schedule' && !index
        const pageShow =
            input.branch_id && branch.id !== input.branch_id ? undefined : input.showtime_id
        const chosen = index
            ? history?.choices?.[Number(index[1]) - 1] || pageShow
            : !fresh && !dated && !movie.id
              ? history?.showtimeId || pageShow
              : undefined
        memory.date = when.date || (!fresh || !history?.branchId ? history?.date : undefined)
        memory.time =
            when.time ||
            ((!fresh || !history?.branchId) && !when.date && !when.period
                ? history?.time
                : undefined)
        memory.period =
            when.period ||
            ((!fresh || !history?.branchId) && !when.date && !when.time
                ? history?.period
                : undefined)
        memory.movieId = movie.id || (!fresh || !history?.branchId ? history?.movieId : undefined)
        if (chosen) {
            memory.showtimeId = chosen
            delete memory.date
            delete memory.time
            delete memory.movieId
            delete memory.period
        }
        const rows = await this.lookup.slots(branch.id, memory)
        if (!rows.length) {
            delete memory.showtimeId
            return reply(
                chosen
                    ? 'Suất này không còn mở bán tại rạp đã chọn. Bạn hãy xem lại lịch chiếu.'
                    : 'Không có suất phù hợp đang mở bán' +
                          (memory.date
                              ? ' ngày ' + memory.date.split('-').reverse().join('/')
                              : ' trong 7 ngày tới') +
                          '. Bạn có thể hỏi ngày khác.',
            )
        }
        const slots = rows.slice(0, 6)
        memory.choices = slots.map((s) => s.id)
        if (slots.length === 1) memory.showtimeId = slots[0].id
        const extra =
            rows.length > 6
                ? 'Đang hiển thị 6 suất đầu. Bạn có thể nhập thêm tên phim hoặc ngày chiếu.'
                : ''
        const note =
            slots.length > 1
                ? 'Nhắn số thứ tự để kiểm tra lại từng suất.'
                : 'Số ghế có thể thay đổi. Chatbot không giữ ghế.'
        return reply(
            [
                ...slots.map((s, i) =>
                    formatSlot(s, i, intent !== 'schedule' || slots.length === 1),
                ),
                extra,
                note,
            ]
                .filter(Boolean)
                .join('\n'),
            slots,
        )
    }
}
