import fs from 'fs/promises'
import { KeyManager } from '../pkg/keyManager/index.js'
import { logger } from './logger.js'

export async function createDirIfNotExists(dir: string): Promise<void> {
    try {
        await fs.access(dir)
    } catch (error) {
        if ((error as NodeJS.ErrnoException).code === 'ENOENT') {
            await fs.mkdir(dir, { recursive: true, mode: 0o755 })
        } else {
            throw error
        }
    }
}

export function isServiceUnavailable(error: unknown): boolean {
    if (typeof error === 'object' && error !== null) {
        const apiError = error as { code?: unknown; status?: unknown }
        if (apiError.code === 503 || apiError.status === 503 || apiError.status === 'UNAVAILABLE') {
            return true
        }
    }

    const message = error instanceof Error ? error.message : String(error)
    return /"code"\s*:\s*503|"status"\s*:\s*"UNAVAILABLE"/i.test(message)
}

export async function retryWithApiKey<T>(
    keyManager: KeyManager,
    operation: (apiKey: string) => Promise<T>,
    maxRetries: number = 5,
): Promise<T> {
    let lastError: Error | null = null

    for (let attempt = 1; attempt <= maxRetries; attempt++) {
        const apiKey = keyManager.getNextKey()
        if (!apiKey) {
            throw new Error('No API key available')
        }

        try {
            return await operation(apiKey)
        } catch (error) {
            lastError = error instanceof Error ? error : new Error(String(error))
            logger.warn(`API attempt ${attempt} failed`, { error: lastError.message })

            if (/RESOURCE_EXHAUSTED|"code"\s*:\s*429/i.test(lastError.message)) {
                throw new Error(
                    'Đã hết hạn mức sử dụng Gemini API. Vui lòng thử lại sau khi hạn mức được làm mới hoặc nâng cấp/bật thanh toán.',
                )
            }

            if (attempt === maxRetries) {
                break
            }
        }
    }

    throw new Error(`API error after ${maxRetries} retries: ${lastError?.message}`)
}
