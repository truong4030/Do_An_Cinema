import BranchWorkspacePage from '../pages/admin/BranchWorkspacePage'
import CinemaBranchesPage from '../pages/admin/CinemaBranchesPage'
import CinemasPage from '../pages/client/CinemasPage'
import ConcessionManagementPage from '../pages/admin/ConcessionManagementPage'
import ConcessionOrdersPage from '../pages/admin/ConcessionOrdersPage'
import VouchersPage from '../pages/client/VouchersPage'
import CheckoutPage from '../pages/client/CheckoutPage'
import VoucherManagementPage from '../pages/admin/VoucherManagementPage'
import { Navigate, Route, Routes } from 'react-router-dom'
import AdminLoginPage from '../pages/admin/AdminLoginPage'
import BoxOfficePage from '../pages/admin/BoxOfficePage'
import BoxOfficePaymentPage from '../pages/admin/BoxOfficePaymentPage'
import TicketSearchPage from '../pages/admin/TicketSearchPage'
import ChatbotDocumentsPage from '../pages/admin/ChatbotDocumentsPage'
import ChatbotCatalogPage from '../pages/admin/ChatbotCatalogPage'
import DashboardPage from '../pages/admin/DashboardPage'
import MovieDetailPage from '../pages/admin/MovieDetailPage'
import MovieFormPage from '../pages/admin/MovieFormPage'
import AdminMoviesPage from '../pages/admin/MoviesPage'
import AdminNewsPage from '../pages/admin/NewsPage'
import NewsFormPage from '../pages/admin/NewsFormPage'
import RevenueStatsPage from '../pages/admin/RevenueStatsPage'
import RoomFormPage from '../pages/admin/RoomFormPage'
import RoomsPage from '../pages/admin/RoomsPage'
import SeatFormPage from '../pages/admin/SeatFormPage'
import SeatsPage from '../pages/admin/SeatsPage'
import ShowtimeFormPage from '../pages/admin/ShowtimeFormPage'
import ShowtimesPage from '../pages/admin/ShowtimesPage'
import StaffPage from '../pages/admin/StaffPage'
import StaffFormPage from '../pages/admin/StaffFormPage'
import PermissionManagementPage from '../pages/admin/PermissionManagementPage'
import BookingPage from '../pages/client/BookingPage'
import BookingHistoryPage from '../pages/client/BookingHistoryPage'
import BookingSuccessPage from '../pages/client/BookingSuccessPage'
import HomePage from '../pages/client/HomePage'
import LoginPage from '../pages/client/LoginPage'
import MoviesPage from '../pages/client/MoviesPage'
import NewsPage from '../pages/client/NewsPage'
import PaymentPage from '../pages/client/PaymentPage'
import ProfilePage from '../pages/client/ProfilePage'
import RegisterPage from '../pages/client/RegisterPage'
import ShowtimePage from '../pages/client/ShowtimePage'
import VerifyOtpPage from '../pages/client/VerifyOtpPage'

const getAuthenticatedLoginRedirect = () => {
  const pendingCheckout = sessionStorage.getItem('pendingBookingCheckout')
  if (!pendingCheckout) return { to: '/' }

  try {
    const checkout = JSON.parse(pendingCheckout)
    if (typeof checkout.showtimeId === 'string' && Array.isArray(checkout.seatIds)) {
      return {
        to: `/showtimes/${encodeURIComponent(checkout.showtimeId)}/booking`,
        state: { resumeCheckout: true },
      }
    }
  } catch (error) {
    console.error('Invalid saved booking checkout:', error)
    sessionStorage.removeItem('pendingBookingCheckout')
  }

  return { to: '/' }
}

const AppRouter = ({ token, setToken, adminToken, setAdminToken }) => {
  const ProtectedRoute = ({ children }) => {
    return token ? children : <Navigate to="/login" replace />
  }

  const AdminRoute = ({ children, permission }) => {
    if (!adminToken) {
      return <Navigate to="/admin/login" replace />
    }

    const adminUser = JSON.parse(localStorage.getItem('adminUser') || '{}')
    if (
      adminUser.role !== 'admin' &&
      adminUser.role !== 'manager_staff' &&
      adminUser.role !== 'ticket_staff'
    ) {
      return <Navigate to="/admin/login" replace />
    }

    if (permission && adminUser.role !== 'admin' && !adminUser.permissions?.includes(permission)) {
      return <Navigate to="/admin/dashboard" replace />
    }
    return children
  }

  const TicketStaffRoute = ({ children, permission }) => {
    if (!adminToken) {
      return <Navigate to="/admin/login" replace />
    }

    const adminUser = JSON.parse(localStorage.getItem('adminUser') || '{}')
    const hasAllowedRole = adminUser.role === 'ticket_staff' || adminUser.role === 'admin' || (permission === 'ticket_view' && adminUser.role === 'manager_staff')
    const hasPermission = adminUser.role === 'admin' || adminUser.permissions?.includes(permission)
    if (!hasAllowedRole || !hasPermission) {
      return <Navigate to={adminUser.role === 'ticket_staff' ? '/' : '/admin/dashboard'} replace />
    }

    return children
  }

  const ManagerRoute = ({ children }) => {
    if (!adminToken) {
      return <Navigate to="/admin/login" replace />
    }

    const adminUser = JSON.parse(localStorage.getItem('adminUser') || '{}')
    if (adminUser.role !== 'admin' && adminUser.role !== 'manager_staff') {
      if (adminUser.role === 'ticket_staff') {
        return <Navigate to="/admin/box-office" replace />
      }
      return <Navigate to="/admin/login" replace />
    }

    return children
  }

  return (
    <Routes>
      {/* Public Routes */}
      <Route path="/" element={<HomePage />} />
      <Route
        path="/login"
        element={
          !token ? (
            <LoginPage onLogin={setToken} />
          ) : (
            <Navigate {...getAuthenticatedLoginRedirect()} replace />
          )
        }
      />
      <Route path="/register" element={!token ? <RegisterPage /> : <Navigate to="/" replace />} />
      <Route path="/verify" element={!token ? <VerifyOtpPage /> : <Navigate to="/" replace />} />

      {/* Admin Login */}
      <Route
        path="/admin/login"
        element={!adminToken ? <AdminLoginPage /> : <Navigate to="/admin/dashboard" replace />}
      />

      {/* User Routes */}
      <Route path="/cinemas" element={<CinemasPage />} />
      <Route path="/movies" element={<MoviesPage />} />
      <Route path="/showtimes" element={<ShowtimePage />} />
      <Route path="/news" element={<NewsPage />} />
      <Route path="/vouchers" element={<VouchersPage />} />
      <Route path="/my-vouchers" element={<ProtectedRoute><VouchersPage wallet /></ProtectedRoute>} />
      <Route path="/booking/:bookingId/checkout" element={<ProtectedRoute><CheckoutPage /></ProtectedRoute>} />
      <Route path="/admin/branch-workspace" element={<AdminRoute><BranchWorkspacePage /></AdminRoute>} />
      <Route path="/admin/branch-workspace/:branchId" element={<AdminRoute><BranchWorkspacePage /></AdminRoute>} />
      <Route path="/admin/cinemas" element={<AdminRoute>{JSON.parse(localStorage.getItem('adminUser')||'{}').role==='admin'?<CinemaBranchesPage/>:<Navigate to="/admin/dashboard" replace/>}</AdminRoute>} />
      <Route path="/admin/concessions" element={<ManagerRoute><ConcessionManagementPage /></ManagerRoute>} />
      <Route path="/admin/concession-orders" element={<AdminRoute permission="concession_fulfill"><ConcessionOrdersPage /></AdminRoute>} />
      <Route path="/admin/vouchers" element={<ManagerRoute><VoucherManagementPage /></ManagerRoute>} />
      <Route
        path="/profile"
        element={
            <ProfilePage />
        }
      />
      <Route
        path="/showtimes/:showtimeId/booking"
        element={
            <BookingPage />
        }
      />
      <Route
        path="/booking/:bookingId/payment"
        element={
            <PaymentPage />
        }
      />
      <Route
        path="/booking-history"
        element={
            <BookingHistoryPage />
        }
      />
      <Route
        path="/booking-success"
        element={
            <BookingSuccessPage />
        }
      />

      {/* Admin Routes */}
      <Route
        path="/admin/dashboard"
        element={
          <ManagerRoute>
            <DashboardPage />
          </ManagerRoute>
        }
      />

      {/* Movie Routes */}
      <Route
        path="/admin/movies"
        element={
          <ManagerRoute>
            <AdminMoviesPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/movies/new"
        element={
          <ManagerRoute>
            <MovieFormPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/movies/:id"
        element={
          <ManagerRoute>
            <MovieDetailPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/movies/:id/edit"
        element={
          <ManagerRoute>
            <MovieFormPage />
          </ManagerRoute>
        }
      />

      {/* News Routes */}
      <Route
        path="/admin/news"
        element={
          <ManagerRoute>
            <AdminNewsPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/news/:id/edit"
        element={
          <ManagerRoute>
            <NewsFormPage />
          </ManagerRoute>
        }
      />

      {/* Room Routes */}
      <Route
        path="/admin/rooms"
        element={
          <ManagerRoute>
            <RoomsPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/rooms/new"
        element={
          <ManagerRoute>
            <RoomFormPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/rooms/:id/edit"
        element={
          <ManagerRoute>
            <RoomFormPage />
          </ManagerRoute>
        }
      />

      {/* Seat Routes */}
      <Route
        path="/admin/seats"
        element={
          <ManagerRoute>
            <SeatsPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/seats/new"
        element={
          <ManagerRoute>
            <SeatFormPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/seats/:id/edit"
        element={
          <ManagerRoute>
            <SeatFormPage />
          </ManagerRoute>
        }
      />

      {/* Showtime Routes */}
      <Route
        path="/admin/showtimes"
        element={
          <ManagerRoute>
            <ShowtimesPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/showtimes/new"
        element={
          <ManagerRoute>
            <ShowtimeFormPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/showtimes/:id/edit"
        element={
          <ManagerRoute>
            <ShowtimeFormPage />
          </ManagerRoute>
        }
      />

      {/* Revenue Stats */}
      <Route
        path="/admin/revenue"
        element={
          <ManagerRoute>
            <RevenueStatsPage />
          </ManagerRoute>
        }
      />

      {/* Staff Management */}
      <Route
        path="/admin/staff"
        element={
          <ManagerRoute>
            <StaffPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/staff/new"
        element={
          <ManagerRoute>
            <StaffFormPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/staff/:id"
        element={
          <ManagerRoute>
            <StaffPage />
          </ManagerRoute>
        }
      />
      <Route
        path="/admin/staff/:id/edit"
        element={
          <ManagerRoute>
            <StaffFormPage />
          </ManagerRoute>
        }
      />

      {/* Permission Management */}
      <Route
        path="/admin/permissions"
        element={
          <AdminRoute>
            <PermissionManagementPage />
          </AdminRoute>
        }
      />

      <Route
        path="/admin/box-office"
        element={
          <TicketStaffRoute permission="ticket_issue">
            <BoxOfficePage />
          </TicketStaffRoute>
        }
      />

      <Route
        path="/admin/box-office/payment/:bookingId"
        element={
          <TicketStaffRoute permission="ticket_issue">
            <BoxOfficePaymentPage />
          </TicketStaffRoute>
        }
      />

      <Route
        path="/admin/ticket-search"
        element={
          <TicketStaffRoute permission="ticket_view">
            <TicketSearchPage />
          </TicketStaffRoute>
        }
      />

      {/* Chatbot Documents */}
      <Route
        path="/admin/chatbot-documents"
        element={
          <AdminRoute>
            <ChatbotDocumentsPage />
          </AdminRoute>
        }
      />
      <Route
        path="/admin/chatbot-catalog"
        element={
          <ManagerRoute>
            <ChatbotCatalogPage />
          </ManagerRoute>
        }
      />

      {/* Default redirects */}
      <Route path="/admin" element={<Navigate to="/admin/movies" replace />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

export default AppRouter
