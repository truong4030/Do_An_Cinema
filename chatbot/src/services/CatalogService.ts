import type { Pool } from 'pg'
import { CatalogItemDatastore } from '../datastore/CatalogItemDatastore.js'
import type { CacheManager } from '../pkg/caching/index.js'
import type { CatalogItem, CatalogItemInput } from '../types/catalogItem.js'
import { logger } from '../utils/logger.js'

export class CatalogValidationError extends Error {
    constructor(message: string) {
        super(message)
        this.name = 'CatalogValidationError'
    }
}

export class CatalogService {
    private catalogItemDatastore: CatalogItemDatastore
    private cacheManager: CacheManager

    constructor({
        pool,
        cacheManager,
    }: {
        pool: Pool
        cacheManager: CacheManager
    }) {
        this.cacheManager = cacheManager
        this.catalogItemDatastore = new CatalogItemDatastore(pool)
    }

    async listItems(): Promise<CatalogItem[]> {
        return this.catalogItemDatastore.listItems()
    }

    async createItem(input: CatalogItemInput): Promise<CatalogItem> {
        const item = await this.catalogItemDatastore.createItem(input)
        await this.invalidateAnswers()
        return item
    }

    async updateItem(id: string, input: CatalogItemInput): Promise<CatalogItem | null> {
        const item = await this.catalogItemDatastore.updateItem(id, input)
        if (item) {
            await this.invalidateAnswers()
        }
        return item
    }

    async deleteItem(id: string): Promise<boolean> {
        const deleted = await this.catalogItemDatastore.deleteItem(id)
        if (deleted) {
            await this.invalidateAnswers()
        }
        return deleted
    }

    private async invalidateAnswers(): Promise<void> {
        try {
            await this.cacheManager.invalidatePattern('question:*')
        } catch (error) {
            logger.error('Failed to invalidate cached chatbot answers', { error })
        }
    }

    static createInput(body: unknown): CatalogItemInput {
        if (!body || typeof body !== 'object' || Array.isArray(body)) {
            throw new CatalogValidationError('Dữ liệu mặt hàng không hợp lệ')
        }
        const values = body as Record<string, unknown>
        const itemType = values.item_type
        const name = typeof values.name === 'string' ? values.name.trim() : ''
        const description = typeof values.description === 'string' ? values.description.trim() : ''
        const price = typeof values.price === 'number' ? values.price : Number.NaN
        const isActive = values.is_active

        if (itemType !== 'service') {
            throw new CatalogValidationError('Combo và bỏng nước được quản lý tại Concession Service')
        }
        if (!name || name.length > 120) {
            throw new CatalogValidationError('Tên phải có từ 1 đến 120 ký tự')
        }
        if (description.length > 1000) {
            throw new CatalogValidationError('Mô tả không được vượt quá 1000 ký tự')
        }
        if (!Number.isFinite(price) || price < 0 || price > 1000000000) {
            throw new CatalogValidationError('Giá phải là số từ 0 đến 1.000.000.000')
        }
        if (typeof isActive !== 'boolean') {
            throw new CatalogValidationError('Trạng thái hoạt động không hợp lệ')
        }

        return {
            item_type: itemType,
            name,
            description,
            price,
            is_active: isActive,
        }
    }
}
