import type { Request, Response } from 'express'
import { validate as isUuid } from 'uuid'
import { CatalogService, CatalogValidationError } from '../services/CatalogService.js'
import { logger } from '../utils/logger.js'

export class CatalogHandler {
    private catalogService: CatalogService

    constructor({ catalogService }: { catalogService: CatalogService }) {
        this.catalogService = catalogService
    }

    listItems = async (_req: Request, res: Response): Promise<void> => {
        try {
            const items = await this.catalogService.listItems()
            res.status(200).json({ success: true, items })
        } catch (error) {
            logger.error('Failed to list chatbot catalog items', { error })
            res.status(500).json({ success: false, message: 'Không thể tải danh mục' })
        }
    }

    createItem = async (req: Request, res: Response): Promise<void> => {
        try {
            const input = CatalogService.createInput(req.body)
            const item = await this.catalogService.createItem(input)
            res.status(201).json({ success: true, item })
        } catch (error) {
            if (error instanceof CatalogValidationError) {
                res.status(400).json({ success: false, message: error.message })
                return
            }
            logger.error('Failed to create chatbot catalog item', { error })
            res.status(500).json({ success: false, message: 'Không thể tạo mặt hàng' })
        }
    }

    updateItem = async (req: Request, res: Response): Promise<void> => {
        try {
            if (!isUuid(req.params.id)) {
                res.status(400).json({ success: false, message: 'Mã mặt hàng không hợp lệ' })
                return
            }
            const input = CatalogService.createInput(req.body)
            const item = await this.catalogService.updateItem(req.params.id, input)
            if (!item) {
                res.status(404).json({ success: false, message: 'Không tìm thấy mặt hàng' })
                return
            }
            res.status(200).json({ success: true, item })
        } catch (error) {
            if (error instanceof CatalogValidationError) {
                res.status(400).json({ success: false, message: error.message })
                return
            }
            logger.error('Failed to update chatbot catalog item', { id: req.params.id, error })
            res.status(500).json({ success: false, message: 'Không thể cập nhật mặt hàng' })
        }
    }

    deleteItem = async (req: Request, res: Response): Promise<void> => {
        try {
            if (!isUuid(req.params.id)) {
                res.status(400).json({ success: false, message: 'Mã mặt hàng không hợp lệ' })
                return
            }
            const deleted = await this.catalogService.deleteItem(req.params.id)
            if (!deleted) {
                res.status(404).json({ success: false, message: 'Không tìm thấy mặt hàng' })
                return
            }
            res.status(200).json({ success: true })
        } catch (error) {
            logger.error('Failed to delete chatbot catalog item', { id: req.params.id, error })
            res.status(500).json({ success: false, message: 'Không thể xóa mặt hàng' })
        }
    }
}
