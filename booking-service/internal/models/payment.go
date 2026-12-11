package models

import "github.com/uptrace/bun"

type Payment struct {
	bun.BaseModel `bun:"table:payments"`

	BookingId string `bun:"booking_id"`
	Status    string `bun:"status"`
}
