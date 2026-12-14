import { Router } from 'express'
import { requireAccess } from '../access.js'
const router = Router()
// Role updates are versioned, validated and audited together by cinema-service.
router.use(['/roles','/permissions'], requireAccess('permission_manage'), (_req, res) => {
  res.status(410).json({ message: 'Hãy tải lại trang và dùng bảng phân quyền chi nhánh' })
})
export default router
