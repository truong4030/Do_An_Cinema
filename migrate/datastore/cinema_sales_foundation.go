package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// All currently sellable rooms remain HQ001. Store immutable branch attribution
// separately so existing Bun models that select bookings.* remain compatible.
func CreateCinemaSalesFoundation(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout = '10s'`,
   `CREATE TABLE IF NOT EXISTS cinema_booking_branches (
    booking_id text PRIMARY KEY REFERENCES bookings(id) ON DELETE CASCADE,
    branch_id text NOT NULL REFERENCES cinema_branches(id),
    assigned_at timestamptz NOT NULL DEFAULT now())`,
   `CREATE INDEX IF NOT EXISTS cinema_booking_branches_branch_idx ON cinema_booking_branches(branch_id,booking_id)`,
   // Serialize the backfill with booking inserts until the trigger is installed.
   `LOCK TABLE bookings IN SHARE ROW EXCLUSIVE MODE`,
   `INSERT INTO cinema_booking_branches(booking_id,branch_id)
     SELECT b.id,m.branch_id FROM bookings b JOIN showtimes st ON st.id=b.showtime_id
     JOIN cinema_room_branches m ON m.room_id=st.room_id
     ON CONFLICT(booking_id) DO NOTHING`,
   `DO $booking_check$ BEGIN
    IF EXISTS(SELECT 1 FROM bookings b LEFT JOIN cinema_booking_branches x ON x.booking_id=b.id WHERE x.booking_id IS NULL)
    THEN RAISE EXCEPTION 'Booking without branch mapping; review existing data before retry'; END IF;
    END; $booking_check$`,
   `CREATE OR REPLACE FUNCTION cinema_snapshot_booking_branch() RETURNS trigger LANGUAGE plpgsql AS $booking_branch$
    DECLARE bid text;
    BEGIN
     SELECT m.branch_id INTO STRICT bid FROM showtimes st JOIN cinema_room_branches m ON m.room_id=st.room_id
       JOIN cinema_branches c ON c.id=m.branch_id AND c.status='ACTIVE' WHERE st.id=NEW.showtime_id FOR SHARE OF st;
     INSERT INTO cinema_booking_branches(booking_id,branch_id) VALUES(NEW.id,bid);
     RETURN NEW;
    END; $booking_branch$`,
   `DROP TRIGGER IF EXISTS cinema_snapshot_booking_branch_trigger ON bookings`,
   `CREATE TRIGGER cinema_snapshot_booking_branch_trigger AFTER INSERT ON bookings FOR EACH ROW EXECUTE FUNCTION cinema_snapshot_booking_branch()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_booking_showtime() RETURNS trigger LANGUAGE plpgsql AS $booking_guard$
    BEGIN
     IF NEW.showtime_id IS DISTINCT FROM OLD.showtime_id THEN
       RAISE EXCEPTION 'Cannot change the showtime of an existing booking' USING ERRCODE='23514';
     END IF;
     RETURN NEW;
    END; $booking_guard$`,
   `DROP TRIGGER IF EXISTS cinema_guard_booking_showtime_trigger ON bookings`,
   `CREATE TRIGGER cinema_guard_booking_showtime_trigger BEFORE UPDATE OF showtime_id ON bookings FOR EACH ROW EXECUTE FUNCTION cinema_guard_booking_showtime()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_booking_seat() RETURNS trigger LANGUAGE plpgsql AS $seat_guard$
    BEGIN
     IF NOT EXISTS(SELECT 1 FROM bookings b JOIN showtimes st ON st.id=b.showtime_id
       JOIN seats s ON s.id=NEW.seat_id AND s.room_id=st.room_id
       JOIN cinema_booking_branches x ON x.booking_id=b.id
       JOIN cinema_room_branches m ON m.room_id=st.room_id AND m.branch_id=x.branch_id
       WHERE b.id=NEW.booking_id)
     THEN RAISE EXCEPTION 'Seat does not belong to the booked showtime room' USING ERRCODE='23514'; END IF;
     RETURN NEW;
    END; $seat_guard$`,
   `DROP TRIGGER IF EXISTS cinema_guard_booking_seat_trigger ON booking_seats`,
   `CREATE TRIGGER cinema_guard_booking_seat_trigger BEFORE INSERT OR UPDATE OF booking_id,seat_id ON booking_seats FOR EACH ROW EXECUTE FUNCTION cinema_guard_booking_seat()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_showtime_room() RETURNS trigger LANGUAGE plpgsql AS $showtime_guard$
    BEGIN
     IF NEW.room_id IS DISTINCT FROM OLD.room_id AND EXISTS(SELECT 1 FROM bookings WHERE showtime_id=OLD.id)
     THEN RAISE EXCEPTION 'Cannot change the room of a showtime with bookings' USING ERRCODE='23514'; END IF;
     RETURN NEW;
    END; $showtime_guard$`,
   `DROP TRIGGER IF EXISTS cinema_guard_showtime_room_trigger ON showtimes`,
   `CREATE TRIGGER cinema_guard_showtime_room_trigger BEFORE UPDATE OF room_id ON showtimes FOR EACH ROW EXECUTE FUNCTION cinema_guard_showtime_room()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_branch_snapshot() RETURNS trigger LANGUAGE plpgsql AS $snapshot_guard$
    BEGIN
     IF NEW.branch_id IS DISTINCT FROM OLD.branch_id OR NEW.booking_id IS DISTINCT FROM OLD.booking_id
     THEN RAISE EXCEPTION 'Cannot change booking branch attribution' USING ERRCODE='23514'; END IF;
     RETURN NEW;
    END; $snapshot_guard$`,
   `DROP TRIGGER IF EXISTS cinema_guard_branch_snapshot_trigger ON cinema_booking_branches`,
   `CREATE TRIGGER cinema_guard_branch_snapshot_trigger BEFORE UPDATE ON cinema_booking_branches FOR EACH ROW EXECUTE FUNCTION cinema_guard_branch_snapshot()`,
   // New branch preparations are explicitly separate from the live HQ001 stock.
   `CREATE TABLE IF NOT EXISTS cinema_setup_inventory (
     branch_id text NOT NULL REFERENCES cinema_branches(id),
     product_id text NOT NULL REFERENCES concession_products(id),
     price bigint NOT NULL CHECK(price BETWEEN 1 AND 10000000),
     stock int NOT NULL CHECK(stock BETWEEN 0 AND 1000000),
     enabled boolean NOT NULL DEFAULT false,
     revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
     updated_at timestamptz NOT NULL DEFAULT now(),
     PRIMARY KEY(branch_id,product_id),
     CHECK(branch_id<>'00000000-0000-4000-8000-000000000001'))`,
   `CREATE TABLE IF NOT EXISTS cinema_setup_inventory_log (
     id bigserial PRIMARY KEY, branch_id text NOT NULL, product_id text NOT NULL,
     actor_id text NOT NULL, actor_name text NOT NULL, old_stock int NOT NULL, new_stock int NOT NULL,
     old_price bigint, new_price bigint NOT NULL, old_enabled boolean, new_enabled boolean NOT NULL,
     reason text NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 250),
     created_at timestamptz NOT NULL DEFAULT now(),
     FOREIGN KEY(branch_id,product_id) REFERENCES cinema_setup_inventory(branch_id,product_id))`,
   `CREATE INDEX IF NOT EXISTS cinema_setup_inventory_log_idx ON cinema_setup_inventory_log(branch_id,product_id,id DESC)`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaSalesFoundation(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   "DROP TRIGGER IF EXISTS cinema_guard_branch_snapshot_trigger ON cinema_booking_branches",
   "DROP TRIGGER IF EXISTS cinema_guard_showtime_room_trigger ON showtimes",
   "DROP TRIGGER IF EXISTS cinema_guard_booking_seat_trigger ON booking_seats",
   "DROP TRIGGER IF EXISTS cinema_guard_booking_showtime_trigger ON bookings",
   "DROP TRIGGER IF EXISTS cinema_snapshot_booking_branch_trigger ON bookings",
   "DROP FUNCTION IF EXISTS cinema_guard_branch_snapshot(), cinema_guard_showtime_room(), cinema_guard_booking_seat(), cinema_guard_booking_showtime(), cinema_snapshot_booking_branch()",
   "DROP TABLE IF EXISTS cinema_setup_inventory_log, cinema_setup_inventory, cinema_booking_branches",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
