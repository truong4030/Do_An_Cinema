import type { Pool } from 'pg'
import type { CacheManager } from '../pkg/caching'
import { CatalogItemDatastore } from '../datastore/CatalogItemDatastore'
import { CinemaAssistant } from './CinemaAssistant'
import { CinemaLookup } from './CinemaLookup'

const branch = { id: 'h1', code: 'HQ001', name: 'HQ Cinema CMC', status: 'ACTIVE', city: 'Hà Nội', phone: '', address: '' }
const motorbike = { item_type: 'service' as const, name: 'Gửi xe máy', price: 5000, description: 'Tầng hầm B1, giá tính theo lượt.' }
const car = { item_type: 'service' as const, name: 'Gửi xe ô tô', price: 20000, description: 'Tầng hầm B2, trong 3 giờ.' }

function setup() {
    jest.spyOn(CinemaLookup.prototype, 'branches').mockResolvedValue([branch])
    jest.spyOn(CinemaLookup.prototype, 'titles').mockResolvedValue([])
    const slots = jest.spyOn(CinemaLookup.prototype, 'slots').mockResolvedValue([])
    const active = jest.spyOn(CatalogItemDatastore.prototype, 'getActiveItems')
        .mockResolvedValue([car, motorbike])
    const cache = { get: async () => null, set: async () => undefined }
    const bot = new CinemaAssistant({} as Pool, cache as unknown as CacheManager)
    return { bot, active, slots }
}
afterEach(() => jest.restoreAllMocks())

test.each([
    ['Phí gửi xe máy là bao nhiêu một lượt?', { branch_id: branch.id }],
    ['Rạp mình có chỗ gửi xe máy không? Giá bao nhiêu?', {}],
    ['Gui xe may bao nhieu tien?', {}],
])('answers from the catalog for %s', async (question, input) => {
    const { bot, slots } = setup()
    const result = await bot.respond(question, 'chat', input)
    expect(result.answer).toContain('5.000')
    expect(result.answer).toContain('B1')
    expect(result.answer).not.toContain('20.000')
    expect(slots).not.toHaveBeenCalled()
})

test('car and motorbike prices stay separate and changes are read immediately', async () => {
    const { bot, active } = setup()
    const result = await bot.respond('HQ001 gửi xe ô tô giá bao nhiêu?', 'chat', {})
    expect(result.branch?.id).toBe(branch.id)
    expect(result.answer).toContain('20.000')
    expect(result.answer).not.toContain('5.000')
    active.mockResolvedValueOnce([{...car, price: 0}])
    expect((await bot.respond('Gửi xe ô tô', 'chat', {})).answer).toMatch(/miễn phí/i)
})

test('does not invent a price or quote a different vehicle if the item is unavailable', async () => {
    const { bot, active } = setup()
    active.mockResolvedValueOnce([car])
    const result = await bot.respond('Phí gửi xe máy?', 'chat', {})
    expect(result.answer).toMatch(/chưa có thông tin/i)
    expect(result.answer).not.toContain('20.000')
})

test('keeps the cinema checks and unrelated requests on their original routes', async () => {
    const { bot, active, slots } = setup()
    expect((await bot.respond('Phí gửi xe máy HQ999?', 'chat', {})).clearBranch).toBe(true)
    await bot.respond('Giá vé bao nhiêu?', 'chat', { branch_id: branch.id })
    expect(slots).toHaveBeenCalledTimes(1)
    expect((await bot.respond('Chính sách đổi trả ra sao?', 'chat', {})).answer).toBeUndefined()
    expect(active).not.toHaveBeenCalled()
})
