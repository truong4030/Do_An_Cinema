import crypto from 'crypto'
import { Request, Response } from 'express'
import { adviseVoucher, isVoucherQuestion } from '../services/VoucherAdvisor.js'
import { ChatService } from '../services/index.js'
import { isServiceUnavailable, logger } from '../utils/index.js'

interface ConversationMessage {
    message: string
    conversation_id?: string | null
    booking_id?: string
}

export class ChatHandler {
    private chatService: ChatService

    constructor({ chatService }: { chatService: ChatService }) {
        this.chatService = chatService
    }

    sendMessage = async (req: Request, res: Response): Promise<void> => {
        try {
            const { message, conversation_id, booking_id } = req.body as ConversationMessage

            if (typeof message !== "string" || !message.trim()) {
                res.status(400).json({
                    success: false,
                    message: 'Tin nhắn không được để trống',
                })
                return
            }

            const conversationId = conversation_id || crypto.randomBytes(16).toString('hex')

            const response = isVoucherQuestion(message)
                ? { answer: await adviseVoucher(message.trim(), req.header("Authorization"), typeof booking_id === "string" ? booking_id : undefined), cached: false }
                : await this.chatService.processQuestion(message.trim())

            res.status(200).json({
                success: true,
                data: {
                    response: response.answer,
                    message: response.answer,
                    conversation_id: conversationId,
                    cached: response.cached,
                },
            })
        } catch (error) {
            logger.error('Error sending message', { error })
            const serviceUnavailable = isServiceUnavailable(error)
            res.status(serviceUnavailable ? 503 : 500).json({
                success: false,
                message: serviceUnavailable
                    ? 'Trợ lý hiện đang bận. Vui lòng thử lại sau ít phút.'
                    : 'Có lỗi xảy ra khi xử lý tin nhắn. Vui lòng thử lại sau.',
            })
        }
    }
}
