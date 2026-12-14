import { Router, type RequestHandler } from 'express'
import database from '../config/database'
import { queryReport, revenueReports, type Report } from '../services/analytics-service'
import { authenticatedUser, reportBranches, ReportError } from '../services/report-access'
import { parseFilters } from '../services/report-filters'

import { spreadsheet } from '../services/spreadsheet'
const router = Router()

function handle(report: Report): RequestHandler {
    return async (req, res) => {
        res.set('Cache-Control', 'private, no-store')
        try {
            const userId = authenticatedUser(req.headers.authorization)
            const { format, ...query } = req.query
            if (format !== undefined && (format !== 'xlsx' || report === 'branches')) throw new ReportError(400, 'Định dạng không hợp lệ')
            const filters = parseFilters(query, report)
            const db = await database.getPool().connect()
            try {
                await db.query('BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY')
                await db.query("SET LOCAL statement_timeout = '7s'")
                const scope = await reportBranches(db, userId, filters.branch)
                const grants = await db.query("SELECT code FROM cinema_access_rules WHERE cinema_can($1,code)",[userId])
                const has = (code:string) => grants.rows.some(g=>g.code===code)
                const check = (code:string) => {
                    if (!has(code)) throw new ReportError(403,'Không được xem hoặc xuất báo cáo này')
                }
                if (report !== 'branches') {
                    if (scope.length>1 || report==='by-branch') check('report_compare')
                    if (['by-movie','by-genre','by-showtime','by-room','occupancy'].includes(report) ||
                        filters.movie || filters.room || filters.showtime) check('report_movie')
                    if (report==='by-product'||report==='inventory') check('report_food')
                    if (report==='by-voucher') check('report_ticket')
                    if (format === 'xlsx') check('report_export')
                }
                const branchIds = scope.map((b) => b.id)
                const data =
                    report === 'branches'
                        ? scope
                        : await queryReport(db, report, branchIds, filters)
                const rows = Array.isArray(data) ? data : [data]
                for (const row of rows) {
                    if (!has('report_ticket')) for (const key of ['ticket_revenue','total_tickets','avg_ticket_price','gross_ticket_revenue','voucher_discount','voucher_bookings']) delete row[key]
                    if (!has('report_food')) delete row.concession_revenue
                }
                await db.query('COMMIT')
                if (format === 'xlsx') {
                    res.set('Content-Type','application/vnd.openxmlformats-officedocument.spreadsheetml.sheet')
                    res.set('Content-Disposition','attachment; filename="HQ-'+report+'.xlsx"')
                    res.send(spreadsheet(rows,scope.map(b=>b.code).join(', '),filters.start,filters.end))
                    return
                }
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
