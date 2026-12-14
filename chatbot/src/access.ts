import type { RequestHandler } from 'express'

// Forward the caller's token, never trust a role or a grant cached at login.
export const requireAccess = (code: string): RequestHandler => async (req, res, next) => {
    const authorization = req.header('Authorization')
    if (!authorization) { res.status(401).json({message:'Vui lòng đăng nhập'}); return }
    try {
        const base = process.env.CINEMA_SERVICE_URL || 'http://cinema-service:8092'
        const response = await fetch(base + '/api/v1/admin/cinemas/access/me', {
            headers: { Authorization: authorization }, signal: AbortSignal.timeout(4000),
        })
        if (!response.ok) {
            const status = [401,403].includes(response.status) ? response.status : 503
            res.status(status).json({message:'Không thể xác nhận quyền truy cập'})
            return
        }
        const result = await response.json() as {data?: {permissions?: string[]}}
        if (!result.data?.permissions?.includes(code)) {
            res.status(403).json({message:'Không có quyền thực hiện thao tác này'})
            return
        }
    } catch {
        res.status(503).json({message:'Chưa kiểm tra được quyền, hãy thử lại'})
        return
    }
    next()
}
