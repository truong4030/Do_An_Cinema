import AccessGate from './AccessGate'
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
      <Route path="/admin/branch-workspace" element={<AccessGate><BranchWorkspacePage /></AccessGate>} />
      <Route path="/admin/branch-workspace/:branchId" element={<AccessGate><BranchWorkspacePage /></AccessGate>} />
      <Route path="/admin/cinemas" element={<AccessGate><CinemaBranchesPage/></AccessGate>} />
      <Route path="/admin/concessions" element={<AccessGate><ConcessionManagementPage /></AccessGate>} />
      <Route path="/admin/concession-orders" element={<AccessGate><ConcessionOrdersPage /></AccessGate>} />
      <Route path="/admin/vouchers" element={<AccessGate><VoucherManagementPage /></AccessGate>} />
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
          <AccessGate>
            <DashboardPage />
          </AccessGate>
        }
      />

      {/* Movie Routes */}
      <Route
        path="/admin/movies"
        element={
          <AccessGate>
            <AdminMoviesPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/movies/new"
        element={
          <AccessGate>
            <MovieFormPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/movies/:id"
        element={
          <AccessGate>
            <MovieDetailPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/movies/:id/edit"
        element={
          <AccessGate>
            <MovieFormPage />
          </AccessGate>
        }
      />

      {/* News Routes */}
      <Route
        path="/admin/news"
        element={
          <AccessGate>
            <AdminNewsPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/news/:id/edit"
        element={
          <AccessGate>
            <NewsFormPage />
          </AccessGate>
        }
      />

      {/* Room Routes */}
      <Route
        path="/admin/rooms"
        element={
          <AccessGate>
            <RoomsPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/rooms/new"
        element={
          <AccessGate>
            <RoomFormPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/rooms/:id/edit"
        element={
          <AccessGate>
            <RoomFormPage />
          </AccessGate>
        }
      />

      {/* Seat Routes */}
      <Route
        path="/admin/seats"
        element={
          <AccessGate>
            <SeatsPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/seats/new"
        element={
          <AccessGate>
            <SeatFormPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/seats/:id/edit"
        element={
          <AccessGate>
            <SeatFormPage />
          </AccessGate>
        }
      />

      {/* Showtime Routes */}
      <Route
        path="/admin/showtimes"
        element={
          <AccessGate>
            <ShowtimesPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/showtimes/new"
        element={
          <AccessGate>
            <ShowtimeFormPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/showtimes/:id/edit"
        element={
          <AccessGate>
            <ShowtimeFormPage />
          </AccessGate>
        }
      />

      {/* Revenue Stats */}
      <Route
        path="/admin/revenue"
        element={
          <AccessGate>
            <RevenueStatsPage />
          </AccessGate>
        }
      />

      {/* Staff Management */}
      <Route
        path="/admin/staff"
        element={
          <AccessGate>
            <StaffPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/staff/new"
        element={
          <AccessGate>
            <StaffFormPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/staff/:id"
        element={
          <AccessGate>
            <StaffPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/staff/:id/edit"
        element={
          <AccessGate>
            <StaffFormPage />
          </AccessGate>
        }
      />

      {/* Permission Management */}
      <Route
        path="/admin/permissions"
        element={
          <AccessGate>
            <PermissionManagementPage />
          </AccessGate>
        }
      />

      <Route
        path="/admin/box-office"
        element={
          <AccessGate>
            <BoxOfficePage />
          </AccessGate>
        }
      />

      <Route
        path="/admin/box-office/payment/:bookingId"
        element={
          <AccessGate>
            <BoxOfficePaymentPage />
          </AccessGate>
        }
      />

      <Route
        path="/admin/ticket-search"
        element={
          <AccessGate>
            <TicketSearchPage />
          </AccessGate>
        }
      />

      {/* Chatbot Documents */}
      <Route
        path="/admin/chatbot-documents"
        element={
          <AccessGate>
            <ChatbotDocumentsPage />
          </AccessGate>
        }
      />
      <Route
        path="/admin/chatbot-catalog"
        element={
          <AccessGate>
            <ChatbotCatalogPage />
          </AccessGate>
        }
      />

      {/* Default redirects */}
      <Route path="/admin" element={<Navigate to="/admin/movies" replace />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

export default AppRouter
