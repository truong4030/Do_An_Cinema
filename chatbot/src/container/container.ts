import { asClass, asFunction, createContainer, InjectionMode } from 'awilix'
import type { Pool } from 'pg'
import DatabaseManager from '../config/database'
import { RedisManager } from '../config/redis'
import { CatalogHandler, ChatHandler, DocumentHandler } from '../handlers'
import { CacheManager, RedisCache } from '../pkg/caching'
import { KeyManager } from '../pkg/keyManager'
import { CatalogService, ChatService, DocumentService, EmbeddingService } from '../services'

export interface AppContainer {
    pool: Pool
    keyManager: KeyManager
    cacheManager: CacheManager
    embeddingService: EmbeddingService
    documentService: DocumentService
    chatService: ChatService
    chatHandler: ChatHandler
    documentHandler: DocumentHandler
    catalogService: CatalogService
    catalogHandler: CatalogHandler
}

export async function createAppContainer(): Promise<AppContainer> {
    const container = createContainer<AppContainer>({
        injectionMode: InjectionMode.PROXY,
    })

    const databaseManager = DatabaseManager.getInstance()
    const dbConnected = await databaseManager.testConnection()
    if (!dbConnected) {
        throw new Error('Failed to connect to PostgreSQL database')
    }

    const pool = databaseManager.getPool()

    const redisManager = RedisManager.getInstance()
    const redisConnected = await redisManager.connect()
    if (!redisConnected) {
        throw new Error('Failed to connect to Redis')
    }

    const isReady = await redisManager.isConnected()
    if (!isReady) {
        throw new Error('Redis connection test failed')
    }

    console.log('All database connections established successfully')

    const redisClient = redisManager.getClient()
    const redisCache = new RedisCache(redisClient)
    const cacheManager = new CacheManager(redisCache)

    container.register({
        pool: asFunction(() => pool).singleton(),

        keyManager: asFunction(() => {
            const geminiKeys = process.env.GEMINI_API_KEY
            if (!geminiKeys) {
                throw new Error('GEMINI_API_KEY environment variable is not set')
            }

            const keyManager = new KeyManager(geminiKeys)
            if (!keyManager.hasKeys()) {
                throw new Error('No valid Gemini API keys provided')
            }

            console.log(`Loaded ${keyManager.getKeyCount()} Gemini API key(s)`)
            return keyManager
        }).singleton(),

        cacheManager: asFunction(() => cacheManager).singleton(),

        embeddingService: asClass(EmbeddingService).singleton(),

        documentService: asClass(DocumentService).singleton(),

        chatService: asClass(ChatService).singleton(),

        chatHandler: asClass(ChatHandler).singleton(),

        documentHandler: asClass(DocumentHandler).singleton(),

        catalogService: asClass(CatalogService).singleton(),

        catalogHandler: asClass(CatalogHandler).singleton(),
    })

    console.log('Dependency injection container initialized')

    return container.cradle
}
