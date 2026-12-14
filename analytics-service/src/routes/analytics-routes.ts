import { Router, type RequestHandler } from 'express'
import database from '../config/database'
import { queryReport, revenueReports, type Report } from '../services/analytics-service'
import { authenticatedUser, reportBranches, ReportError } from '../services/report-access'
import { parseFilters } from '../services/report-filters'

const router = Router()

function handle(report: Report): RequestHandler {
    return async (req, res) => {
        res.set('Cache-Control', 'private, no-store')
        try {
            const userId = authenticatedUser(req.headers.authorization)
            const filters = parseFilters(req.query, report)
            const db = await database.getPool().connect()
            try {
                await db.query('BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY')
                await db.query("SET LOCAL statement_timeout = '7s'")
                const scope = await reportBranches(db, userId, filters.branch)
                const branchIds = scope.map((b) => b.id)
                const data =
                    report === 'branches'
                        ? scope
                        : await queryReport(db, report, branchIds, filters)
                await db.query('COMMIT')
                res.json({
                    success: true,
                    data,
                    meta: { branch_ids: branchIds, timezone: 'Asia/Ho_Chi_Minh', currency: 'VND' },
                })
            } catch (error) {
                await db.query('ROLLBACK')
                throw error
            } finally {
                db.release()
            }
        } catch (error) {
            if (error instanceof ReportError) {
                res.status(error.status).json({ success: false, message: error.message })
            } else {
                console.error('Analytics query failed', report, (error as { code?: string }).code)
                res.status(500).json({ success: false, message: 'Không tải được dữ liệu thống kê' })
            }
        }
    }
}

router.get('/branches', handle('branches'))
router.get('/inventory', handle('inventory'))
router.get('/occupancy', handle('occupancy'))
for (const report of revenueReports) router.get('/revenue/' + report, handle(report))

export default router
