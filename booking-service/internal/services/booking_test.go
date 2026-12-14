package services

import (
 "context"
 "errors"
 "testing"

 "booking-service/internal/models"
 "github.com/google/uuid"
)

func TestSearchTicketsRejectsInvalidScopeBeforeDependencies(t *testing.T) {
 service := &BookingService{}
 id := uuid.NewString()
 for _, tc := range []struct{ branch, booking, showtime, ticket string }{
  {"", id, "", ""},
  {"bad", id, "", ""},
  {id, "", "", ""},
  {id, id, id, ""},
  {id, "", "", "bad"},
 } {
  got, err := service.SearchTickets(context.Background(), id, tc.branch, tc.booking, tc.showtime, tc.ticket)
  if !errors.Is(err, ErrInvalidBookingData) || got != nil {
   t.Fatalf("SearchTickets(%+v) = %v, %v; want invalid booking data before accessing DB", tc, got, err)
  }
 }
}

func TestEnrichBookingHistoryReturnsEmptyWithoutDependencies(t *testing.T) {
 service := &BookingService{}
 for _, bookings := range [][]*models.Booking{nil, {}} {
  got, err := service.enrichBookingsWithShowtimeData(context.Background(), bookings)
  if err != nil || got == nil || len(got) != 0 {
   t.Fatalf("enrichBookingsWithShowtimeData() = %v, %v; want non-nil empty history", got, err)
  }
 }
}
