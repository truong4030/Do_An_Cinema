import crypto from 'crypto'
import type { Request, Response } from 'express'
import type { Pool } from 'pg'
import type { ChatService } from '../services/ChatService'
import type { CacheManager } from '../pkg/caching'
import { CinemaAssistant } from '../services/CinemaAssistant'
import { isServiceUnavailable, logger, validateQuestion, ValidationError } from '../utils/index.js'

const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i

export class ChatHandler {
    private assistant: CinemaAssistant
    private chatService: ChatService

    constructor({
        chatService,
        pool,
        cacheManager,
    }: { chatService: ChatService; pool: Pool; cacheManager: CacheManager }) {
        this.chatService = chatService
        this.assistant = new CinemaAssistant(pool, cacheManager)
    }

    sendMessage = async (req: Request, res: Response): Promise<void> => {
        res.set('Cache-Control', 'private, no-store')
        try {
            const { message, conversation_id, booking_id, branch_id, showtime_id } = req.body || {}
            if (
                typeof message !== 'string' ||
                !message.trim() ||
                message.length > 1000 ||
                [booking_id, branch_id, showtime_id].some(
                    (v) => v != null && (typeof v !== 'string' || !uuid.test(v)),
                ) ||
                (conversation_id != null &&
                    (typeof conversation_id !== 'string' ||
                        !/^[a-f0-9]{32}$/i.test(conversation_id)))
            ) {
                res.status(400).json({
                    success: false,
                    message: 'Nội dung hoặc thông tin tra cứu không hợp lệ.',
                })
                return
            }
            const text = message.trim()
            if (!/^\d{1,2}$/.test(text)) validateQuestion(text)
            const conversationId = conversation_id || crypto.randomBytes(16).toString('hex')
            const live = await this.assistant.respond(
                text,
                conversationId,
                {
                    booking_id,
                    branch_id,
                    showtime_id,
                },
                req.header('Authorization'),
            )
            const response = live.answer
                ? { answer: live.answer, cached: false }
                : await this.chatService.processQuestion(text, live.branch)
            res.status(200).json({
                success: true,
                data: {
                    response: response.answer,
                    message: response.answer,
                    conversation_id: conversationId,
                    cached: response.cached,
                    branch_id: live.branch?.id ?? (live.clearBranch ? null : undefined),
                    showtimes: live.choices,
                },
            })
        } catch (error) {
            if (error instanceof ValidationError) {
                res.status(400).json({
                    success: false,
                    message: 'Bạn hãy nhập lại câu hỏi hoặc chọn một gợi ý bên dưới.',
                })
                return
            }
            logger.error('Không thể xử lý câu hỏi', {
                type: error instanceof Error ? error.name : 'unknown',
            })
            res.status(isServiceUnavailable(error) ? 503 : 500).json({
                success: false,
                message: 'Chưa thể kiểm tra dữ liệu lúc này. Bạn vui lòng thử lại sau.',
            })
        }
    }
}
