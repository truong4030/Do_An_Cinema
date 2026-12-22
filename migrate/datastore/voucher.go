package datastore

import (
	"context"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// Additive migration: existing bookings retain their original price.
func CreateVoucherTables(ctx context.Context, db *bun.DB) error {
	statements := []string{
		`ALTER TABLE bookings ADD COLUMN IF NOT EXISTS original_amount numeric(10,2),
   ADD COLUMN IF NOT EXISTS discount_amount numeric(10,2) NOT NULL DEFAULT 0,
   ADD COLUMN IF NOT EXISTS voucher_code text,
   ADD COLUMN IF NOT EXISTS checkout_status text NOT NULL DEFAULT 'LEGACY'`,
		`UPDATE bookings SET original_amount=total_amount WHERE original_amount IS NULL`,
		`CREATE TABLE IF NOT EXISTS booking_seats (
   booking_id text NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
   seat_id text NOT NULL REFERENCES seats(id),
   seat_number text NOT NULL, price numeric(10,2) NOT NULL,
   PRIMARY KEY (booking_id,seat_id))`,
		`CREATE TABLE IF NOT EXISTS vouchers (
   id text PRIMARY KEY, code text NOT NULL UNIQUE, name text NOT NULL,
   description text NOT NULL DEFAULT '', discount_type text NOT NULL CHECK(discount_type IN ('FIXED','PERCENTAGE')),
   discount_value bigint NOT NULL CHECK(discount_value > 0),
   max_discount bigint NOT NULL DEFAULT 0 CHECK(max_discount >= 0),
   min_order_amount bigint NOT NULL DEFAULT 0 CHECK(min_order_amount >= 0),
   min_ticket_quantity int NOT NULL DEFAULT 1 CHECK(min_ticket_quantity > 0),
   total_quantity int NOT NULL CHECK(total_quantity > 0),
   claimed_quantity int NOT NULL DEFAULT 0 CHECK(claimed_quantity >= 0 AND claimed_quantity <= total_quantity),
   target_type text NOT NULL DEFAULT 'ALL' CHECK(target_type IN ('ALL','NEW_CUSTOMER')),
   start_at timestamptz NOT NULL, end_at timestamptz NOT NULL CHECK(end_at > start_at),
   status text NOT NULL DEFAULT 'DRAFT' CHECK(status IN ('DRAFT','ACTIVE','INACTIVE')),
   created_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
   CHECK(discount_type <> 'PERCENTAGE' OR discount_value <= 100))`,
		`CREATE TABLE IF NOT EXISTS user_vouchers (
   id text PRIMARY KEY, user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
   voucher_id text NOT NULL REFERENCES vouchers(id), claimed_at timestamptz NOT NULL DEFAULT now(),
   UNIQUE(user_id,voucher_id))`,
		`CREATE TABLE IF NOT EXISTS voucher_usages (
   id text PRIMARY KEY, user_voucher_id text NOT NULL REFERENCES user_vouchers(id),
   booking_id text NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
   original_amount bigint NOT NULL, discount_amount bigint NOT NULL, final_amount bigint NOT NULL,
   status text NOT NULL CHECK(status IN ('RESERVED','USED','RELEASED')),
   reserved_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL, used_at timestamptz)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS voucher_booking_active ON voucher_usages(booking_id) WHERE status IN ('RESERVED','USED')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS voucher_user_active ON voucher_usages(user_voucher_id) WHERE status IN ('RESERVED','USED')`,
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, stmt := range statements {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return err
			}
		}
		return nil
	})
}

func DropVoucherTables(ctx context.Context, db *bun.DB) error {
	_, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS voucher_usages, user_vouchers, vouchers, booking_seats")
	return err
}

// Add the permission without granting it to existing staff automatically.
func SeedVoucherPermission(ctx context.Context, db *bun.DB) error {
 var managed bool
 if err:=db.NewRaw("SELECT to_regclass('cinema_access_rules') IS NOT NULL").Scan(ctx,&managed);err!=nil{return err}
 if managed{return nil}

	_, err := db.ExecContext(ctx, "INSERT INTO permissions(id,name,code,description) VALUES(?,?,?,?) ON CONFLICT(code) DO UPDATE SET name=EXCLUDED.name, description=EXCLUDED.description", uuid.NewString(), "Quản lý khuyến mãi", "voucher_manage", "Quản lý voucher và chương trình khuyến mãi")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO role_permissions(id,role_id,permission_id) SELECT ?,r.id,p.id FROM roles r CROSS JOIN permissions p WHERE r.name='admin' AND p.code='voucher_manage' AND NOT EXISTS(SELECT 1 FROM role_permissions rp WHERE rp.role_id=r.id AND rp.permission_id=p.id)", uuid.NewString())
	return err
}
