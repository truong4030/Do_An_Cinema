import { GoogleGenAI } from '@google/genai'
import { KeyManager } from '../pkg/keyManager/index.js'
import { geminiRequest, TemporaryGeminiError } from './GeminiRequest.js'
import { retryWithApiKey } from '../utils/index.js'

export class EmbeddingService {
    private keyManager: KeyManager

    constructor({ keyManager }: { keyManager: KeyManager }) {
        this.keyManager = keyManager
    }

    // Only interactive questions use a short deadline. Document indexing keeps its own retry policy.
    async embedQuestion(text: string): Promise<number[]> {
        return geminiRequest('embedding', async (abortSignal, timeout) => {
            const apiKey = this.keyManager.getNextKey()
            if (!apiKey) throw new Error('No API key available')
            const values = await this.requestVector(apiKey, text, { abortSignal, httpOptions: { timeout } })
            if (!values.length) throw new TemporaryGeminiError(false)
            return values
        })
    }

    async embeddingText(text: string): Promise<number[]> {
        return retryWithApiKey(this.keyManager, (apiKey) => this.requestVector(apiKey, text))
    }

    private async requestVector(
        apiKey: string,
        text: string,
        config?: { abortSignal: AbortSignal; httpOptions: { timeout: number } },
    ): Promise<number[]> {
        const ai = new GoogleGenAI({ apiKey })
        const response = await ai.models.embedContent({
            model: 'gemini-embedding-001',
            contents: text,
            config,
        })
        return response.embeddings?.[0]?.values ?? []
    }
}
