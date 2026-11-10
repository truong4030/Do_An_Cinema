package services

import (
	"context"
	"testing"

	"booking-service/internal/models"
)

func TestEnrichTicketsWithBookingDataReturnsEmptyWithoutDependencies(t *testing.T) {
	service := &BookingService{}

	for _, tickets := range [][]*models.Ticket{nil, {}} {
		got, err := service.enrichTicketsWithBookingData(context.Background(), tickets, nil)
		if err != nil {
			t.Fatalf("enrichTicketsWithBookingData() error = %v", err)
		}
		if got == nil {
			t.Fatal("enrichTicketsWithBookingData() returned nil tickets")
		}
		if len(got) != 0 {
			t.Fatalf("enrichTicketsWithBookingData() returned %d tickets, want 0", len(got))
		}
	}
}
