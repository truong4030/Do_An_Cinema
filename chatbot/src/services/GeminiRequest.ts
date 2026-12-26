import { logger } from '../utils/logger.js'

type Stage = 'embedding' | 'primary' | 'fallback'
const budgets: Record<Stage, number> = { embedding: 8_000, primary: 10_000, fallback: 12_000 }

export class TemporaryGeminiError extends Error {
    readonly status = 503
    constructor(readonly canFallback = true) {
        super('Gemini is temporarily unavailable')
        this.name = 'TemporaryGeminiError'
    }
}

// Do not log SDK messages: they may contain request data or credentials.
function failureCode(error: unknown): string {
    if (!error || typeof error !== 'object') return 'OTHER'
    const e = error as {
        status?: number | string
        code?: number | string
        name?: string
        cause?: { code?: string }
        message?: string
    }
    const status = String(e.status ?? e.code ?? '')
    if (/^\d{3}$/.test(status)) return status
    if (status === 'UNAVAILABLE') return '503'
    if (status === 'DEADLINE_EXCEEDED') return '504'
    if (status === 'RESOURCE_EXHAUSTED') return '429'
    if (/^(AbortError|TimeoutError)$/.test(e.name || '')) return 'TIMEOUT'
    if (/^(ETIMEDOUT|ECONNRESET|ECONNREFUSED|EAI_AGAIN|UND_ERR_CONNECT_TIMEOUT|UND_ERR_HEADERS_TIMEOUT)$/.test(
        String(e.cause?.code ?? e.code ?? ''),
    )) return 'NETWORK'
    const message = String(e.message ?? '')
    if (/RESOURCE_EXHAUSTED|"code"\s*:\s*429\b/i.test(message)) return '429'
    if (/DEADLINE_EXCEEDED|timed? ?out/i.test(message)) return 'TIMEOUT'
    if (/"status"\s*:\s*"UNAVAILABLE"/i.test(message)) return '503'
    return message.match(/"code"\s*:\s*(\d{3})\b/)?.[1] ?? 'OTHER'
}

// Bound each user-facing operation, including an SDK request that has stopped responding.
export async function geminiRequest<T>(
    stage: Stage,
    operation: (signal: AbortSignal, timeout: number) => Promise<T>,
): Promise<T> {
    const timeout = budgets[stage]
    const started = Date.now()
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    const deadline = new Promise<never>((_, reject) => {
        timer = setTimeout(() => {
            reject(new TemporaryGeminiError())
            controller.abort()
        }, timeout)
    })
    try {
        const result = await Promise.race([deadline, operation(controller.signal, timeout)])
        logger.info('Gemini request completed', { stage, elapsedMs: Date.now() - started })
        return result
    } catch (error) {
        const code = controller.signal.aborted
            ? 'TIMEOUT'
            : error instanceof TemporaryGeminiError ? 'EMPTY' : failureCode(error)
        logger.warn('Gemini request failed', { stage, code, elapsedMs: Date.now() - started })
        // A quota rejection or blocked/empty response should not be sent to another model.
        if (code === '429') throw new TemporaryGeminiError(false)
        if (['408', '500', '502', '503', '504', 'TIMEOUT', 'NETWORK'].includes(code)) {
            throw new TemporaryGeminiError()
        }
        throw error
    } finally {
        if (timer !== undefined) clearTimeout(timer)
    }
}
