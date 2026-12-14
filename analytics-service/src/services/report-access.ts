import type { PoolClient } from 'pg'
import jwt from 'jsonwebtoken'

export class ReportError extends Error {
    constructor(
        readonly status: number,
        message: string,
    ) {
        super(message)
    }
}

export function authenticatedUser(header?: string): string {
    const secret = process.env.JWT_SECRET
    if (!secret) throw new ReportError(503, 'Chưa cấu hình xác thực cho báo cáo')
    const bearer = /^Bearer (\S+)$/i.exec(header || '')
    if (bearer) {
        try {
            const claims = jwt.verify(bearer[1], secret, { algorithms: ['HS256'] })
            if (
                typeof claims !== 'string' &&
                typeof claims.userId === 'string' &&
                claims.userId.length > 0 &&
                typeof claims.exp === 'number'
            ) {
                return claims.userId
            }
        } catch {
            // Do not log credentials or return JWT parser details.
        }
    }
    throw new ReportError(401, 'Vui lòng đăng nhập lại')
}

export interface Branch {
    id: string
    code: string
    name: string
}

// All reports and the branch picker use the same current database permissions.
// The requesting token identifies the user only. Role and assignment changes
// take effect on the next request, even for an unexpired token.
export async function reportBranches(db: PoolClient, userId: string, branchId?: string) {
    const { rows } = await db.query<Branch>(
        `
        SELECT c.id, c.code, c.name
        FROM users u
        JOIN roles r ON r.id = u.role_id
        CROSS JOIN cinema_branches c
        WHERE u.id = $1 AND cinema_can(u.id,'report_view') AND upper(u.status) = 'ACTIVE' AND c.status = 'ACTIVE'
          AND ($2::text IS NULL OR c.id = $2)
          AND (r.name = 'admin' OR (
              r.name = 'manager_staff'
              AND EXISTS (SELECT 1 FROM role_permissions rp
                          JOIN permissions p ON p.id = rp.permission_id
                          WHERE rp.role_id = r.id AND p.code = 'report_view')
              AND EXISTS (SELECT 1 FROM cinema_staff_scope a
                          WHERE a.user_id = u.id AND a.branch_id = c.id)
          ))
        ORDER BY c.code, c.id`,
        [userId, branchId ?? null],
    )
    if (!rows.length) throw new ReportError(403, 'Không có quyền xem báo cáo tại chi nhánh này')
    return rows
}
