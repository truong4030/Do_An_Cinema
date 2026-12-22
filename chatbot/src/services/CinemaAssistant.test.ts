import type { Pool } from 'pg'
import type { CacheManager } from '../pkg/caching'
import { CinemaAssistant, findFilm } from './CinemaAssistant'
import { calendar, type Cinema, CinemaLookup, mentionedBranches, type Slot } from './CinemaLookup'

const branch = (code: string, name: string, status = 'ACTIVE'): Cinema => ({
    id: 'id-' + code,
    code,
    name: 'HQ Cinema ' + name,
    status,
    city: 'Hà Nội',
    phone: '',
    address: '',
})
const first = branch('HQ001', 'Trung Tâm')
const second = branch('HQ002', 'Cầu Giấy')
const draft = branch('HQ003', 'Hà Đông', 'DRAFT')
const branches = [first, second, draft]
const movies = [{ id: 'film', title: 'Mùa hè xanh' }]
const slot: Slot = {
    id: 'slot',
    movie_id: 'film',
    title: movies[0].title,
    starts_at: '20/12/2026 18:00',
    room_number: 1,
    format: '2D',
    base_price: '65000',
    regular: 2,
    vip: 1,
    couple: 0,
    remaining: 3,
}

function setup() {
    const state = new Map()
    const cache = {
        get: jest.fn(async (key) => state.get(key)),
        set: jest.fn(async (key, value) => {
            state.set(key, value)
        }),
    }
    jest.spyOn(CinemaLookup.prototype, 'branches').mockResolvedValue(branches)
    jest.spyOn(CinemaLookup.prototype, 'titles').mockResolvedValue(movies)
    const shows = jest.spyOn(CinemaLookup.prototype, 'slots').mockResolvedValue([slot])
    const food = jest
        .spyOn(CinemaLookup.prototype, 'food')
        .mockImplementation(async (id) => [
            { name: 'Coca-Cola M', price: id === second.id ? 27000 : 25000, category: 'DRINK' },
        ])
    const assistant = new CinemaAssistant({} as Pool, cache as unknown as CacheManager)
    return { assistant, cache, shows, food }
}

afterEach(() => jest.restoreAllMocks())

test('matches district, full code and ambiguous city without guessing', () => {
    expect(mentionedBranches('Cau Giay', branches).matches).toEqual([second])
    expect(mentionedBranches('hq 002', branches).matches).toEqual([second])
    expect(mentionedBranches('HQ0020', branches).unknown).toBe(true)
    expect(mentionedBranches('Hà Nội', branches).matches).toEqual([first, second])
})

test('understands Vietnam midnight, dates and clock times', () => {
    const now = new Date('2026-12-31T17:01Z')
    expect(calendar('hôm nay', now).date).toBe('2027-01-01')
    expect(calendar('tối mai', now)).toMatchObject({ date: '2027-01-02', period: 'evening' })
    expect(calendar('20/1/2027 lúc 7h30 tối', now)).toMatchObject({
        date: '2027-01-20',
        time: '19:30',
    })
    expect(calendar('31/2/2027', now).error).toBeTruthy()
    expect(calendar('25:10', now).error).toBeTruthy()
})

test('does not substitute an unrelated movie for a missing title', () => {
    expect(findFilm('Lịch chiếu phim Mua he', movies).id).toBe('film')
    expect(findFilm('Lịch chiếu phim không tồn tại', movies).error).toBeTruthy()
    expect(
        findFilm('Phim "mùa hè"', [...movies, { id: 'b', title: 'Mùa hè đỏ' }]).error,
    ).toBeTruthy()
})

test('requests a branch before reading inventory, and never uses a different chat selection', async () => {
    const { assistant, food } = setup()
    const list = await assistant.respond('Bỏng nước', 'one', {})
    expect(list.answer).not.toContain('HQ003')
    expect(food).not.toHaveBeenCalled()
    expect((await assistant.respond('Cầu Giấy', 'one', {})).answer).toContain('27.000')
    expect((await assistant.respond('Còn HQ001 thì sao', 'one', {})).answer).toContain('25.000')
    expect((await assistant.respond('Bỏng nước', 'two', {})).clearBranch).toBe(true)
})

test('inactive, invalid and ambiguous mentions never fall back to the previous cinema', async () => {
    const { assistant, shows } = setup()
    for (const message of ['Lịch chiếu Hà Đông', 'Giá vé HQ999', 'HQ001 hoặc HQ002']) {
        const result = await assistant.respond(message, 'chat', { branch_id: first.id })
        expect(result.clearBranch).toBe(true)
        expect(result.answer).not.toMatch(/HQ003|Hà Đông/)
    }
    expect(shows).not.toHaveBeenCalled()
})

test('rechecks the selected show and keeps response data and personal data out of memory', async () => {
    const { assistant, shows, cache } = setup()
    const result = await assistant.respond('Lịch chiếu Cầu Giấy', 'one', {}, 'Bearer private')
    expect(result.answer).toContain('97.500')
    expect(result.choices?.[0].remaining).toBe(3)
    shows.mockResolvedValueOnce([{ ...slot, remaining: 0, regular: 0, vip: 0 }])
    const next = await assistant.respond('Còn ghế không?', 'one', {})
    expect(next.answer).toContain('không còn ghế')
    expect(shows).toHaveBeenLastCalledWith(
        second.id,
        expect.objectContaining({ showtimeId: slot.id }),
    )
    expect(JSON.stringify(cache.set.mock.calls)).not.toMatch(/private|65000|remaining|Mùa hè xanh/)
})

test('retains the film and date when the customer picks a cinema in the next message', async () => {
    const { assistant, shows } = setup()
    await assistant.respond('Lịch chiếu phim Mùa hè xanh 20/12/2026', 'one', {})
    await assistant.respond('HQ002', 'one', {})
    expect(shows).toHaveBeenCalledWith(
        second.id,
        expect.objectContaining({ date: '2026-12-20', movieId: 'film' }),
    )
})

test('a wallet question still needs sign-in after picking a cinema', async () => {
    const { assistant } = setup()
    await assistant.respond('Voucher của tôi', 'one', {})
    expect((await assistant.respond('HQ002', 'one', {})).answer).toContain('đăng nhập')
})

test('unverified checkout cannot expose its branch or trigger voucher advice', async () => {
    const { assistant } = setup()
    const result = await assistant.respond('Ưu đãi', 'one', { booking_id: 'unknown' })
    expect(result.answer).toContain('Không thể tra cứu')
    expect(result.branch).toBeUndefined()
})

test('generic questions retain selected cinema for the document assistant', async () => {
    const { assistant } = setup()
    await assistant.respond('Cầu Giấy', 'one', {})
    const fallback = await assistant.respond('Chính sách đổi trả ra sao?', 'one', {})
    expect(fallback.branch?.id).toBe(second.id)
    expect(fallback.answer).toBeUndefined()
})
