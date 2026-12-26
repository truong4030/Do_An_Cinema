import type { Request, Response } from 'express'
import type { Pool } from 'pg'
import { ChatHandler } from '../handlers/ChatHandler'
import type { CacheManager } from '../pkg/caching'
import { KeyManager } from '../pkg/keyManager'
import { ChatService } from './ChatService'
import { EmbeddingService } from './EmbeddingService'

const mockEmbed = jest.fn()
const mockGenerate = jest.fn()

jest.mock('@google/genai', () => ({
    GoogleGenAI: jest.fn(() => ({
        models: { generateContent: mockGenerate, embedContent: mockEmbed },
    })),
}))
jest.mock('../utils/logger', () => ({
    logger: { info: jest.fn(), warn: jest.fn(), error: jest.fn() },
}))

const question = 'Đi xem phim cần đến sớm bao lâu?'
const answer = { text: 'Bạn nên đến trước 15 phút.' }
const settings = { primary: process.env.CHAT_MODEL, backup: process.env.CHAT_FALLBACK_MODEL }
function setup() {
    const keyManager = new KeyManager('test')
    const embeddingService = new EmbeddingService({ keyManager })
    const cache = { get: jest.fn(async () => null), set: jest.fn(async () => undefined) }
    const pool = { query: jest.fn(async () => ({ rows: [] })) }
    const service = new ChatService({
        pool: pool as unknown as Pool,
        keyManager,
        embeddingService,
        cacheManager: cache as unknown as CacheManager,
    })
    const handler = new ChatHandler({
        chatService: service,
        pool: pool as unknown as Pool,
        cacheManager: cache as unknown as CacheManager,
    })
    return { service, cache, embeddingService, handler }
}

beforeEach(() => {
    jest.useFakeTimers()
    process.env.CHAT_MODEL = 'model-a'
    process.env.CHAT_FALLBACK_MODEL = 'model-b'
    mockEmbed.mockReset().mockResolvedValue({ embeddings: [{ values: [1, 2] }] })
    mockGenerate.mockReset().mockResolvedValue(answer)
})

afterEach(() => {
    jest.useRealTimers()
    if (settings.primary === undefined) delete process.env.CHAT_MODEL
    else process.env.CHAT_MODEL = settings.primary
    if (settings.backup === undefined) delete process.env.CHAT_FALLBACK_MODEL
    else process.env.CHAT_FALLBACK_MODEL = settings.backup
})

test('a normal question makes one request and stores only the completed answer', async () => {
    const { service, cache } = setup()
    expect((await service.processQuestion(question)).answer).toEqual(answer.text)
    expect(mockGenerate).toHaveBeenCalledTimes(1)
    expect(mockEmbed).toHaveBeenCalledTimes(1)
    expect(cache.set).toHaveBeenCalledTimes(1)
    expect(jest.getTimerCount()).toBe(0)
})

test.each([503, 504, 502])('switches model once on upstream %i', async (status) => {
    mockGenerate.mockRejectedValueOnce({ status })
    const { service } = setup()
    expect((await service.processQuestion(question)).answer).toEqual(answer.text)
    expect(mockGenerate.mock.calls.map(([c]) => c.model)).toEqual(['model-a', 'model-b'])
})

test('aborts a hanging primary after ten seconds and calls the backup once', async () => {
    mockGenerate.mockImplementationOnce(() => new Promise(() => {}))
    const { service } = setup()
    const pending = service.processQuestion(question)
    await jest.advanceTimersByTimeAsync(10001)
    expect((await pending).answer).toEqual(answer.text)
    expect(mockGenerate.mock.calls[0][0].config.abortSignal.aborted).toBe(true)
    expect(mockGenerate.mock.calls[1][0].model).toBe('model-b')
    expect(mockGenerate).toHaveBeenCalledTimes(2)
    expect(jest.getTimerCount()).toBe(0)
})

test('a hanging embedding stops before chat generation and is never cached', async () => {
    mockEmbed.mockImplementationOnce(() => new Promise(() => {}))
    const { service, cache } = setup()
    const check = expect(service.processQuestion(question)).rejects.toMatchObject({ status: 503 })
    await jest.advanceTimersByTimeAsync(8001)
    await check
    expect(mockEmbed.mock.calls[0][0].config.abortSignal.aborted).toBe(true)
    expect(mockGenerate).not.toHaveBeenCalled()
    expect(cache.set).not.toHaveBeenCalled()
})

test('both model timeouts are bounded and do not cause retries or caching', async () => {
    mockGenerate.mockImplementation(() => new Promise(() => {}))
    const { service, cache } = setup()
    const check = expect(service.processQuestion(question)).rejects.toMatchObject({ status: 503 })
    await jest.advanceTimersByTimeAsync(22001)
    await check
    expect(mockGenerate).toHaveBeenCalledTimes(2)
    expect(mockGenerate.mock.calls[1][0].config.abortSignal.aborted).toBe(true)
    expect(cache.set).not.toHaveBeenCalled()
    expect(jest.getTimerCount()).toBe(0)
})

test.each([400, 403])('does not repeatedly send rejected requests on %i', async (status) => {
    mockGenerate.mockRejectedValueOnce({ status })
    const { service } = setup()
    await expect(service.processQuestion(question)).rejects.toMatchObject({ status })
    expect(mockGenerate).toHaveBeenCalledTimes(1)
})

test('document indexing still uses the existing embedding method', async () => {
    const { embeddingService } = setup()
    expect(await embeddingService.embeddingText('Nội quy rạp thử nghiệm')).toEqual([1, 2])
    expect(mockEmbed.mock.calls[0][0].config).toBeUndefined()
})

test('an empty reply is not cached', async () => {
    const { service, cache } = setup()
    mockGenerate.mockResolvedValueOnce({ text: '  ' })
    await expect(service.processQuestion(question)).rejects.toMatchObject({ status: 503 })
    expect(mockGenerate).toHaveBeenCalledTimes(1)
    expect(cache.set).not.toHaveBeenCalled()
})

test('defaults to Lite but keeps a distinct fallback for existing installations', async () => {
    delete process.env.CHAT_MODEL
    delete process.env.CHAT_FALLBACK_MODEL
    const { service } = setup()
    mockGenerate.mockRejectedValueOnce({ status: 'UNAVAILABLE' })
    await service.processQuestion(question)
    expect(mockGenerate.mock.calls.map(([c]) => c.model)).toEqual(['gemini-3.5-flash-lite', 'gemini-3.8-flash'])
    process.env.CHAT_MODEL = 'gemini-3.8-flash'
    mockGenerate.mockClear().mockRejectedValueOnce({ status: 503 })
    await service.processQuestion(question)
    expect(mockGenerate.mock.calls.map(([c]) => c.model)).toEqual(['gemini-3.8-flash', 'gemini-3.5-flash-lite'])
})

test('an identical backup is not retried', async () => {
    process.env.CHAT_FALLBACK_MODEL = 'model-a'
    mockGenerate.mockRejectedValueOnce({ status: 503 })
    const { service } = setup()
    await expect(service.processQuestion(question)).rejects.toMatchObject({ status: 503 })
    expect(mockGenerate).toHaveBeenCalledTimes(1)
})

test('does not retry or cache a quota rejection', async () => {
    const { service, cache } = setup()
    mockGenerate.mockRejectedValueOnce({ status: 429 })
    await expect(service.processQuestion(question)).rejects.toMatchObject({ status: 503 })
    expect(mockGenerate).toHaveBeenCalledTimes(1)
    expect(cache.set).not.toHaveBeenCalled()
})

test('does not generate an answer for an empty embedding', async () => {
    mockEmbed.mockResolvedValueOnce({ embeddings: [] })
    const { service, cache } = setup()
    await expect(service.processQuestion(question)).rejects.toMatchObject({ status: 503 })
    expect(mockGenerate).not.toHaveBeenCalled()
    expect(cache.set).not.toHaveBeenCalled()
})

test('the message endpoint returns a safe 503 if both models fail', async () => {
    const { handler } = setup()
    mockGenerate.mockRejectedValue({ status: 503, message: 'provider internals' })
    const req = { body: { message: 'Nội quy của rạp là gì?' }, header: jest.fn() } as unknown as Request
    const res = { set: jest.fn(), status: jest.fn().mockReturnThis(), json: jest.fn() }
    await handler.sendMessage(req, res as unknown as Response)
    expect(mockGenerate).toHaveBeenCalledTimes(2)
    expect(res.status).toHaveBeenCalledWith(503)
    expect(res.json).toHaveBeenCalledWith({
        success: false, message: 'Chưa thể kiểm tra dữ liệu lúc này. Bạn vui lòng thử lại sau.',
    })
})
