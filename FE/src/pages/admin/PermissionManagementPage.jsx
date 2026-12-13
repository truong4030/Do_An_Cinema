import { useEffect, useState } from 'react'
import { FaSave, FaUndo } from 'react-icons/fa'
import AdminLayout from '../../components/admin/AdminLayout'
import Card from '../../components/common/Card'
import Button from '../../components/common/Button'
import LoadingSpinner from '../../components/common/LoadingSpinner'
import { permissionService, refreshAdminUserInfo } from '../../services/permissionService'

const PermissionManagementPage = () => {
  const [roles, setRoles] = useState([])
  const [permissions, setPermissions] = useState([])
  const [rolePermissions, setRolePermissions] = useState({}) // { roleId: [permissionIds] }
  const [originalPermissions, setOriginalPermissions] = useState({})
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [showPermissionCodes, setShowPermissionCodes] = useState(false)
  const [error, setError] = useState('')
  const [successMessage, setSuccessMessage] = useState('')

  useEffect(() => {
    fetchData()
  }, [])

  const fetchData = async () => {
    try {
      setLoading(true)
      setError('')

      const [rolesRes, permissionsRes] = await Promise.all([
        permissionService.getAllRoles(),
        permissionService.getAllPermissions()
      ])

      if (!rolesRes.success || !permissionsRes.success) {
        setError('Không thể tải dữ liệu')
        return
      }

      setRoles(rolesRes.data || [])
      setPermissions(permissionsRes.data || [])

      // Fetch permissions for each role
      const rolePermsMap = {}
      for (const role of rolesRes.data || []) {
        const rolePermsRes = await permissionService.getRolePermissions(role.id)
        if (rolePermsRes.success && rolePermsRes.data) {
          rolePermsMap[role.id] = (rolePermsRes.data.permissions || []).map(p => p.id)
        }
      }

      setRolePermissions(rolePermsMap)
      setOriginalPermissions(JSON.parse(JSON.stringify(rolePermsMap)))
    } catch (err) {
      setError('Lỗi khi tải dữ liệu: ' + err.message)
      console.error('Error:', err)
    } finally {
      setLoading(false)
    }
  }

  const togglePermission = (roleId, permissionId) => {
    setRolePermissions(prev => {
      const current = prev[roleId] || []
      const hasPermission = current.includes(permissionId)

      return {
        ...prev,
        [roleId]: hasPermission
          ? current.filter(id => id !== permissionId)
          : [...current, permissionId]
      }
    })
  }

  const hasChanges = () => {
    return JSON.stringify(rolePermissions) !== JSON.stringify(originalPermissions)
  }

  const handleSave = async () => {
    if (!hasChanges()) {
      setSuccessMessage('Không có thay đổi để lưu')
      setTimeout(() => setSuccessMessage(''), 3000)
      return
    }

    try {
      setSaving(true)
      setError('')
      setSuccessMessage('')

      // Update permissions for each role that changed
      for (const roleId in rolePermissions) {
        const original = originalPermissions[roleId] || []
        const current = rolePermissions[roleId] || []

        if (JSON.stringify(original.sort()) !== JSON.stringify(current.sort())) {
          await permissionService.updateRolePermissions(roleId, current)
        }
      }

      setSuccessMessage('Cập nhật phân quyền thành công! Đang làm mới thông tin người dùng...')
      setOriginalPermissions(JSON.parse(JSON.stringify(rolePermissions)))

      // Refresh admin user info in localStorage with latest permissions
      const refreshed = await refreshAdminUserInfo()
      if (refreshed) {
        setSuccessMessage('Cập nhật phân quyền thành công! Đã làm mới thông tin người dùng.')
        // Reload page to reflect changes in menu
        setTimeout(() => {
          window.location.reload()
        }, 1500)
      } else {
        setSuccessMessage('Cập nhật phân quyền thành công! Hãy tải lại trang để xem thay đổi.')
        setTimeout(() => {
          window.location.reload()
        }, 2000)
      }
    } catch (err) {
      setError('Lỗi khi lưu phân quyền: ' + (err.response?.data?.message || err.message))
      console.error('Error:', err)
    } finally {
      setSaving(false)
    }
  }

  const handleReset = () => {
    setRolePermissions(JSON.parse(JSON.stringify(originalPermissions)))
    setError('')
    setSuccessMessage('')
  }

  const getRoleName = (roleName) => {
    const roleMap = {
      admin: 'Quản trị viên',
      manager_staff: 'Nhân viên quản lý rạp',
      ticket_staff: 'Nhân viên bán vé',
      customer: 'Khách hàng'
    }
    return roleMap[roleName] || roleName
  }

  const getRoleDescription = (description) => {
    const descriptionMap = {
      'System administrator with full access': 'Quản trị viên hệ thống với toàn quyền',
      'Cinema manager staff': 'Nhân viên quản lý rạp chiếu',
      'Cinema ticket staff': 'Nhân viên bán vé rạp chiếu',
      'Regular customer': 'Khách hàng thông thường'
    }
    return descriptionMap[description] || description
  }

  const getPermissionName = (permissionCode, permissionName) => {
    const permissionMap = {
      movie_manage: 'Quản lý phim',
      showtime_manage: 'Quản lý suất chiếu',
      seat_manage: 'Quản lý ghế',
      report_view: 'Xem báo cáo, thống kê',
      profile_view: 'Xem hồ sơ',
      profile_update: 'Cập nhật hồ sơ',
      booking_create: 'Đặt vé',
      booking_manage: 'Quản lý đặt vé',
      ticket_issue: 'Xuất vé',
      payment_process: 'Xử lý thanh toán',
      ticket_view: 'Xem vé',
      staff_manage: 'Quản lý nhân viên',
      news_manage: 'Quản lý tin tức',
      permission_manage: 'Quản lý phân quyền',
      concession_manage: 'Quản lý bỏng nước',
      concession_fulfill: 'Giao bỏng nước',
      voucher_manage: 'Quản lý khuyến mãi'
    }
    return permissionMap[permissionCode] || permissionName
  }

  if (loading) {
    return (
      <AdminLayout>
        <div className="flex justify-center items-center h-64">
          <LoadingSpinner size="lg" />
        </div>
      </AdminLayout>
    )
  }

  return (
    <AdminLayout>
      <div className="space-y-6">
        {/* Header */}
        <div className="flex justify-between items-center">
          <div>
            <h1 className="text-3xl font-bold text-gray-900">Quản lý phân quyền</h1>
            <p className="mt-2 text-gray-600">
              Gán và bỏ gán quyền cho từng vai trò
            </p>
          </div>

          <div className="flex gap-3">
            <Button
              variant="secondary"
              onClick={handleReset}
              disabled={!hasChanges() || saving}
            >
              <FaUndo className="mr-2" />
              Đặt lại
            </Button>
            <Button
              variant="primary"
              onClick={handleSave}
              disabled={!hasChanges() || saving}
            >
              <FaSave className="mr-2" />
              {saving ? 'Đang lưu...' : 'Lưu thay đổi'}
            </Button>
          </div>
        </div>

        {/* Messages */}
        {error && (
          <div className="bg-red-50 border border-red-200 text-red-800 px-4 py-3 rounded">
            {error}
          </div>
        )}

        {successMessage && (
          <div className="bg-green-50 border border-green-200 text-green-800 px-4 py-3 rounded">
            {successMessage}
          </div>
        )}

        {/* Permission Matrix */}
        <Card>
          <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
            <h2 className="text-base font-semibold text-gray-900">Bảng phân quyền theo vai trò</h2>
            <label className="flex items-center gap-2 text-sm text-gray-600 cursor-pointer">
              <input type="checkbox" checked={showPermissionCodes} onChange={e => setShowPermissionCodes(e.target.checked)} />
              Hiện mã quyền kỹ thuật
            </label>
          </div>
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-gray-200">
              <thead className="bg-gray-50">
                <tr>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider sticky left-0 bg-gray-50 z-10">
                    Vai trò
                  </th>
                  {permissions.map(permission => (
                    <th
                      key={permission.id}
                      className="px-4 py-3 text-center text-sm font-medium text-gray-700"
                      style={{ minWidth: '140px' }}
                      scope="col"
                      title={permission.code}
                    >
                      <div className="flex flex-col items-center">
                        <span>{getPermissionName(permission.code, permission.name)}</span>
                        {showPermissionCodes && (
                          <span className="text-xs text-gray-400 font-normal mt-1">
                            {permission.code}
                          </span>
                        )}
                      </div>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="bg-white divide-y divide-gray-200">
                {roles.map(role => (
                  <tr key={role.id} className="hover:bg-gray-50">
                    <td className="px-6 py-4 whitespace-nowrap sticky left-0 bg-white z-10">
                      <div className="flex flex-col">
                        <span className="text-sm font-medium text-gray-900">
                          {getRoleName(role.name)}
                        </span>
                        <span className="text-xs text-gray-500">{getRoleDescription(role.description)}</span>
                      </div>
                    </td>
                    {permissions.map(permission => {
                      const hasPermission = (rolePermissions[role.id] || []).includes(permission.id)
                      return (
                        <td key={permission.id} className="px-4 py-4 text-center">
                          <input
                            type="checkbox"
                            checked={hasPermission}
                            aria-label={`${getRoleName(role.name)} – ${getPermissionName(permission.code, permission.name)}`}
                            onChange={() => togglePermission(role.id, permission.id)}
                            className="w-5 h-5 text-blue-600 rounded focus:ring-blue-500 cursor-pointer"
                          />
                        </td>
                      )
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>

        {/* Legend */}
        <Card>
          <h3 className="text-lg font-semibold mb-3">Hướng dẫn</h3>
          <ul className="list-disc list-inside space-y-2 text-sm text-gray-600">
            <li>Tích chọn ô để gán quyền cho vai trò</li>
            <li>Bỏ tích để gỡ quyền khỏi vai trò</li>
            <li>Nhấn "Lưu thay đổi" để áp dụng các thay đổi</li>
            <li>Trang sẽ tự động tải lại sau khi lưu để cập nhật danh mục chức năng</li>
          </ul>
        </Card>
      </div>
    </AdminLayout>
  )
}

export default PermissionManagementPage
