import type { NextFunction, Request, Response } from 'express'
import jwt, { type JwtPayload } from 'jsonwebtoken'
import { logger } from '../utils/logger.js'

interface AdminTokenPayload extends JwtPayload {
    role?: string
}

export function requireManager(req: Request, res: Response, next: NextFunction): void {
    const authHeader = req.header('Authorization')
    const token = authHeader?.startsWith('Bearer ') ? authHeader.slice(7) : ''
    const secret = process.env.JWT_SECRET

    if (!token) {
        res.status(401).json({ success: false, message: 'Cần đăng nhập quản trị viên' })
        return
    }
    if (!secret) {
        logger.error('JWT_SECRET is required to manage chatbot catalog items')
        res.status(503).json({ success: false, message: 'Dịch vụ xác thực chưa được cấu hình' })
        return
    }

    try {
        const decoded = jwt.verify(token, secret, { algorithms: ['HS256'] })
        if (typeof decoded === 'string') {
            res.status(401).json({ success: false, message: 'Token không hợp lệ' })
            return
        }

        const role = (decoded as AdminTokenPayload).role
        if (role !== 'admin' && role !== 'manager_staff') {
            res.status(403).json({ success: false, message: 'Bạn không có quyền quản lý danh mục' })
            return
        }

        next()
    } catch (error) {
        logger.warn('Chatbot catalog request rejected due to invalid token', { error })
        res.status(401).json({ success: false, message: 'Token không hợp lệ hoặc đã hết hạn' })
    }
}
