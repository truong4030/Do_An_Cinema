import { cinemaService } from '../../services/cinemaService'
import { useState, useEffect } from 'react'
import {
  FaBars,
  FaChartBar,
  FaClock,
  FaCouch,
  FaDoorOpen,
  FaFilm,
  FaMoneyBillWave,
  FaNewspaper,
  FaRobot,
  FaSearch,
  FaShoppingCart,
  FaSignOutAlt,
  FaTimes,
  FaUser,
  FaUserShield,
} from 'react-icons/fa'
import { useLocation, useNavigate } from 'react-router-dom'

const SIDEBAR_PREFERENCE_KEY = 'adminSidebarOpen'

export default function AdminLayout({ children, operations = false }) {
  const navigate = useNavigate()
  const location = useLocation()
  const [isSidebarOpen, setIsSidebarOpen] = useState(() => (
    window.innerWidth >= 1024 &&
    sessionStorage.getItem(SIDEBAR_PREFERENCE_KEY) !== 'false'
  ))
  const [adminUser, setAdminUser] = useState(() => 
    JSON.parse(localStorage.getItem('adminUser') || '{}')
  )
  const userPermissions = adminUser?.permissions || []
  const canWorkspace=adminUser.role==='admin'||userPermissions.includes('concession_manage')||
    (adminUser.role==='manager_staff'&&(userPermissions.includes('seat_manage')||userPermissions.includes('showtime_manage')))
  const [workspaceBranches,setWorkspaceBranches]=useState([])
  const workspaceID=location.pathname.match(/^\/admin\/branch-workspace\/([^/]+)$/)?.[1]||''
  useEffect(()=>{
    let live=true
    if(canWorkspace&&!operations)cinemaService.workspaces().then(rows=>{if(live)setWorkspaceBranches(rows)}).catch(()=>{if(live)setWorkspaceBranches([])})
    return()=>{live=false}
  },[canWorkspace,adminUser?.id,operations])

  // Auto-open/close sidebar based on screen size
  useEffect(() => {
    const handleResize = () => {
      setIsSidebarOpen(
        window.innerWidth >= 1024 &&
        sessionStorage.getItem(SIDEBAR_PREFERENCE_KEY) !== 'false'
      )
    }

    handleResize()

    window.addEventListener('resize', handleResize)

    return () => window.removeEventListener('resize', handleResize)
  }, [])

  useEffect(() => {
    const handleAdminUserUpdate = () => {
      const updatedAdminUser = JSON.parse(localStorage.getItem('adminUser') || '{}')
      setAdminUser(updatedAdminUser)
    }

    window.addEventListener('adminUserUpdated', handleAdminUserUpdate)

    return () => window.removeEventListener('adminUserUpdated', handleAdminUserUpdate)
  }, [])

  const hasPermission = (permissionCode) => {
    if (!permissionCode) return true
    return (["report_view","voucher_manage","concession_manage","concession_fulfill","ticket_view","ticket_issue"].includes(permissionCode) && adminUser.role === "admin") || userPermissions.includes(permissionCode)
  }

  const isItemVisible = (item) => {
    if (['seat_manage','showtime_manage'].includes(item.permission))
      return adminUser.role === 'admin' || (adminUser.role === 'manager_staff' && hasPermission(item.permission))
    if (item.workspaceOnly) return canWorkspace
    if (item.adminOnly) return adminUser.role === 'admin'
    if (!item.permission) return true

    return hasPermission(item.permission)
  }

  const handleLogout = () => {
    localStorage.removeItem('adminToken')
    localStorage.removeItem('adminUser')
    window.dispatchEvent(new Event('tokenChange'))
    navigate('/admin/login')
  }

  const isActiveRoute = (path) => {
    return location.pathname === path || location.pathname.startsWith(path + '/')
  }

  const navItems = [
    {
      path: '/admin/dashboard',
      label: 'Dashboard',
      icon: FaChartBar,
      permission: 'profile_view',
    },
    {path:"/admin/branch-workspace", label:"Không gian chi nhánh", icon:FaDoorOpen, workspaceOnly:true},
    {path:"/admin/cinemas", label:"Quản lý chi nhánh", icon:FaDoorOpen, adminOnly:true},
    {path:"/admin/concessions", label:"Quản lý bỏng nước", icon:FaMoneyBillWave, permission:"concession_manage"},
    {path:"/admin/concession-orders", label:"Giao bỏng nước", icon:FaMoneyBillWave, permission:"concession_fulfill"},
    {path:"/admin/vouchers", label:"Quản lý khuyến mãi", icon:FaMoneyBillWave, permission:"voucher_manage"},
    {
      path: '/admin/movies',
      label: 'Quản lý phim',
      icon: FaFilm,
      permission: 'movie_manage',
    },
    {
      path: '/admin/news',
      label: 'Tin tức',
      icon: FaNewspaper,
      permission: 'news_manage',
    },
    {
      path: '/admin/rooms',
      label: 'Phòng chiếu',
      icon: FaDoorOpen,
      permission: 'seat_manage',
    },
    {
      path: '/admin/seats',
      label: 'Ghế ngồi',
      icon: FaCouch,
      permission: 'seat_manage',
    },
    {
      path: '/admin/showtimes',
      label: 'Lịch chiếu',
      icon: FaClock,
      permission: 'showtime_manage',
    },
    {
      path: '/admin/box-office',
      label: 'Bán vé tại quầy',
      icon: FaShoppingCart,
      permission: 'ticket_issue',
    },
    {
      path: '/admin/ticket-search',
      label: 'Xuất vé',
      icon: FaSearch,
      permission: 'ticket_view',
    },
    {
      path: '/admin/revenue',
      label: 'Doanh thu',
      icon: FaMoneyBillWave,
      permission: 'report_view',
    },
    {
      path: '/admin/staff',
      label: 'Nhân viên',
      icon: FaUser,
      permission: 'staff_manage',
    },
    {
      path: '/admin/permissions',
      label: 'Phân quyền',
      icon: FaUserShield,
      permission: 'permission_manage',
    },
    {
      path: '/admin/chatbot-documents',
      label: 'Chatbot Documents',
      icon: FaRobot,
      permission: 'news_manage',
    },
    {
      path: '/admin/chatbot-catalog',
      label: 'Dịch vụ Chatbot',
      icon: FaRobot,
      permission: 'news_manage',
    },
  ]

  return (
    <div className="min-h-screen bg-gradient-to-br from-gray-50 via-blue-50/30 to-gray-50">
      <header className="bg-gradient-to-r from-slate-800 via-slate-700 to-slate-800 text-white shadow-lg sticky top-0 z-50 h-16 border-b border-slate-600/50">
        <div className="px-3 sm:px-6 h-full flex items-center">
          <div className="flex items-center justify-between w-full">
            <div className="flex items-center gap-4">
              <button
                type="button"
                onClick={() => {
                  setIsSidebarOpen((isOpen) => {
                    const nextIsOpen = !isOpen
                    if (window.innerWidth >= 1024) {
                      sessionStorage.setItem(SIDEBAR_PREFERENCE_KEY, String(nextIsOpen))
                    }
                    return nextIsOpen
                  })
                }}
                aria-label={isSidebarOpen ? 'Thu gọn menu' : 'Mở menu'}
                aria-expanded={isSidebarOpen}
                className="p-2 rounded-lg bg-transparent border-none text-white cursor-pointer transition-colors duration-150 hover:bg-white/10 flex items-center justify-center"
              >
                {isSidebarOpen ? <FaTimes size={20} /> : <FaBars size={20} />}
              </button>
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 bg-gradient-to-br from-red-500 to-orange-600 rounded-lg flex items-center justify-center shadow-lg">
                  <FaFilm className="text-white text-lg" />
                </div>
                <div>
                  <h1 className="text-base sm:text-xl font-bold m-0">
                    HQ Cinema Admin
                  </h1>
                  <p className="hidden sm:block text-xs text-slate-300 m-0">
                    Hệ thống quản lý rạp chiếu phim
                  </p>
                </div>
              </div>
            </div>

            <div className="flex items-center gap-4">
              {!operations&&canWorkspace&&workspaceBranches.length>0&&<select aria-label="Mở không gian chi nhánh" title="Mở không gian thiết lập chi nhánh" className="hidden md:block max-w-48 rounded bg-slate-700 text-white px-2 py-1.5 text-sm border border-slate-500" value={workspaceID} onChange={e=>navigate('/admin/branch-workspace/'+e.target.value)}>
                <option value="" disabled>Không gian chi nhánh</option>
                {workspaceBranches.map(b=><option key={b.id} value={b.id}>{b.code} – {b.name}</option>)}
              </select>}
              <div className="hidden lg:flex items-center gap-2 px-3 py-1.5 bg-white/10 rounded-lg max-w-48 truncate">
                <FaUser className="text-sm text-blue-300" />
                <span className="text-sm text-white">
                  {adminUser?.name || 'Admin'}
                </span>
              </div>
              <button
                type="button"
                onClick={handleLogout}
                aria-label="Đăng xuất"
                className="flex items-center gap-2 bg-red-600 hover:bg-red-700 px-4 py-2 rounded-lg text-white cursor-pointer transition-all duration-200 shadow-sm hover:shadow-md text-sm font-medium"
              >
                <FaSignOutAlt size={16} />
                <span className="hidden sm:inline">Đăng xuất</span>
              </button>
            </div>
          </div>
        </div>
      </header>

      <div className="flex items-start">
        {isSidebarOpen && (
          <div
            className="lg:hidden fixed inset-x-0 top-16 bottom-0 bg-gray-900/50 backdrop-blur-sm z-30"
            onClick={() => setIsSidebarOpen(false)}
            aria-hidden="true"
          />
        )}
        <aside
          aria-label="Thanh điều hướng quản trị"
          aria-hidden={!isSidebarOpen}
          className={`${isSidebarOpen ? 'translate-x-0 lg:w-64 border-r' : '-translate-x-full lg:translate-x-0 lg:w-0'} fixed lg:sticky top-16 left-0 self-start z-40 w-64 shrink-0 h-[calc(100vh-4rem)] transition-all duration-300 bg-white border-gray-200 overflow-hidden`}
          style={{ height: 'calc(100dvh - 4rem)' }}
        >
          {isSidebarOpen && (
          <div className="flex flex-col h-full min-h-0 w-64 bg-white">
            <nav aria-label="Danh mục chức năng" className="flex-1 min-h-0 overflow-y-auto overflow-x-hidden overscroll-contain py-4">
              <div className="px-4 flex flex-col gap-1">
                {navItems.map((item) => {
                  const IconComponent = item.icon
                  const isActive = isActiveRoute(item.path)

                  // Check if menu item should be visible based on permissions
                  if (!isItemVisible(item)) return null

                  return (
                    <button
                      type="button"
                      key={item.path}
                      onClick={() => {
                        const activeWorkspace = workspaceBranches.find(b=>b.id===workspaceID && b.status==='ACTIVE')
                        const manage = ['/admin/rooms','/admin/seats','/admin/showtimes'].includes(item.path)
                        navigate(manage && activeWorkspace ? item.path+'?branch_id='+activeWorkspace.id : item.path)
                        if (window.innerWidth < 1024) {
                          setIsSidebarOpen(false)
                        }
                      }}
                      className={`flex items-center gap-3 w-full px-4 py-3 rounded-lg border-none cursor-pointer transition-all duration-150 text-sm relative ${
                        isActive
                          ? 'bg-gradient-to-r from-blue-50 to-indigo-50/50 text-blue-700 font-semibold border-l-4 border-blue-600'
                          : 'bg-transparent text-gray-500 font-medium border-l-4 border-transparent hover:bg-gray-50 hover:text-gray-900'
                      }`}
                    >
                      <IconComponent size={18} />
                      <span>{item.label}</span>
                    </button>
                  )
                })}
              </div>
            </nav>
            <footer className="shrink-0 px-3 py-3 bg-gray-50 border-t border-gray-200 text-center text-xs text-gray-500">
              <p className="m-0">HQ Cinema Admin v1.0</p>
              <p className="mt-1 mb-0">© 2026 All rights reserved</p>
            </footer>
          </div>
          )}
        </aside>

        <main className="flex-1 min-w-0 min-h-[calc(100vh-4rem)] bg-gray-50">
          <div className="p-4 sm:p-6 xl:p-8">
            <div className="max-w-[1400px] mx-auto">{children}</div>
          </div>
        </main>
      </div>
    </div>
  )
}
