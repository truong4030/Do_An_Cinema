package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// Phase 7A: authoritative booking claims and payment attribution. No branch activation.
func CreateCinemaPaymentIntegrity(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout='10s'`,
   `DO $preflight$ BEGIN
    IF EXISTS(SELECT 1 FROM payments GROUP BY booking_id HAVING count(*)>1) THEN
     RAISE EXCEPTION 'Duplicate payments per booking; reconcile historical records before migration';
    END IF;
    IF EXISTS(SELECT 1 FROM payments WHERE transaction_id IS NOT NULL AND btrim(transaction_id)<>'' GROUP BY payment_method,lower(btrim(transaction_id)) HAVING count(*)>1) THEN
     RAISE EXCEPTION 'Duplicate provider transaction reference; reconcile historical records before migration';
    END IF;
   END; $preflight$`,
   `CREATE UNIQUE INDEX IF NOT EXISTS cinema_payment_booking_uq ON payments(booking_id)`,
   `CREATE UNIQUE INDEX IF NOT EXISTS cinema_payment_transaction_uq ON payments(payment_method,lower(btrim(transaction_id))) WHERE transaction_id IS NOT NULL AND btrim(transaction_id)<>''`,
   `CREATE INDEX IF NOT EXISTS cinema_booking_seats_seat_idx ON booking_seats(seat_id,booking_id)`,
   `CREATE INDEX IF NOT EXISTS cinema_booking_showtime_state_idx ON bookings(showtime_id,status,id)`,
   `CREATE OR REPLACE VIEW cinema_branch_payments AS
    SELECT p.id AS payment_id,p.booking_id,x.branch_id,p.amount,p.payment_method,p.status,p.transaction_id,p.payment_date
    FROM payments p JOIN cinema_booking_branches x ON x.booking_id=p.booking_id`,
   `CREATE OR REPLACE VIEW cinema_branch_tickets AS
    SELECT t.id AS ticket_id,t.booking_id,x.branch_id,t.showtime_id,t.seat_id,t.status,t.created_at
    FROM tickets t JOIN cinema_booking_branches x ON x.booking_id=t.booking_id`,
   // The seat row serializes competing inserts even if Redis is empty or expired.
   `CREATE OR REPLACE FUNCTION cinema_guard_seat_claim() RETURNS trigger LANGUAGE plpgsql AS $claim$
   DECLARE show_id text; bk_status text; expected_price numeric; seat_label text;
   BEGIN
    IF TG_OP='UPDATE' THEN
     IF (NEW.booking_id,NEW.seat_id,NEW.seat_number,NEW.price) IS DISTINCT FROM (OLD.booking_id,OLD.seat_id,OLD.seat_number,OLD.price) THEN
      RAISE EXCEPTION 'Booking seat snapshot is immutable' USING ERRCODE='23514';
     END IF;
     RETURN NEW;
    END IF;
    SELECT showtime_id,status INTO STRICT show_id,bk_status FROM bookings WHERE id=NEW.booking_id;
    SELECT round(st.base_price*CASE s.seat_type WHEN 'REGULAR' THEN 1 WHEN 'VIP' THEN 1.5 WHEN 'COUPLE' THEN 2.5 END,2),
      s.row_number||s.seat_number INTO expected_price,seat_label
      FROM seats s JOIN showtimes st ON st.room_id=s.room_id AND st.id=show_id WHERE s.id=NEW.seat_id AND s.status='AVAILABLE' FOR UPDATE OF s;
    IF expected_price IS NULL OR expected_price<=0 OR NEW.price<>expected_price OR NEW.seat_number<>seat_label
    THEN RAISE EXCEPTION 'Invalid seat price, label or availability' USING ERRCODE='23514'; END IF;
    IF bk_status IN ('PENDING','CONFIRMED') AND (
     EXISTS(SELECT 1 FROM booking_seats bs JOIN bookings b ON b.id=bs.booking_id WHERE bs.seat_id=NEW.seat_id AND b.showtime_id=show_id AND b.id<>NEW.booking_id AND b.status IN ('PENDING','CONFIRMED'))
     OR EXISTS(SELECT 1 FROM tickets t WHERE t.seat_id=NEW.seat_id AND t.showtime_id=show_id AND t.booking_id<>NEW.booking_id)
    ) THEN RAISE EXCEPTION 'Seat already claimed for this showtime' USING ERRCODE='23505'; END IF;
    RETURN NEW;
   END; $claim$`,
   `DROP TRIGGER IF EXISTS cinema_guard_seat_claim_trigger ON booking_seats`,
   `CREATE TRIGGER cinema_guard_seat_claim_trigger BEFORE INSERT OR UPDATE ON booking_seats FOR EACH ROW EXECUTE FUNCTION cinema_guard_seat_claim()`,
   // Called while holding the booking row. Recheck checkout snapshots rather than
   // current menu prices; voucher and concession services lock the same booking.
   `CREATE OR REPLACE FUNCTION cinema_assert_payable(bid text) RETURNS text LANGUAGE plpgsql AS $payable$
   DECLARE b bookings%ROWTYPE; branch text; seat_total numeric; seat_count bigint;
   BEGIN
    SELECT * INTO STRICT b FROM bookings WHERE id=bid FOR UPDATE;
    SELECT x.branch_id INTO branch FROM cinema_booking_branches x JOIN cinema_branches c ON c.id=x.branch_id
      JOIN showtimes st ON st.id=b.showtime_id JOIN rooms r ON r.id=st.room_id AND r.branch_id=x.branch_id
      WHERE x.booking_id=bid AND c.status='ACTIVE' AND r.status='ACTIVE' AND st.status='SCHEDULED' AND st.start_time>now()
      FOR SHARE OF st,r;
    IF branch IS NULL OR b.status<>'PENDING' OR b.checkout_status NOT IN ('CONFIRMED','LEGACY')
       OR b.created_at+interval '5 minutes'<=now() OR b.total_amount<=0
    THEN RAISE EXCEPTION 'Booking not payable: branch, state or expiry' USING ERRCODE='23514'; END IF;
    PERFORM s.id FROM seats s JOIN booking_seats bs ON bs.seat_id=s.id WHERE bs.booking_id=bid ORDER BY s.id FOR UPDATE OF s;
    SELECT count(*),coalesce(sum(price),0) INTO seat_count,seat_total FROM booking_seats WHERE booking_id=bid;
    IF seat_count<1 OR seat_total<>coalesce(b.original_amount,b.total_amount)
       OR b.discount_amount<0 OR b.concession_amount<0 OR b.total_amount<>seat_total-b.discount_amount+b.concession_amount
    THEN RAISE EXCEPTION 'Checkout amount or seat snapshot mismatch' USING ERRCODE='23514'; END IF;
    IF EXISTS(SELECT 1 FROM booking_seats mine JOIN booking_seats other ON other.seat_id=mine.seat_id AND other.booking_id<>bid
      JOIN bookings ob ON ob.id=other.booking_id WHERE mine.booking_id=bid AND ob.showtime_id=b.showtime_id AND ob.status IN ('PENDING','CONFIRMED'))
      OR EXISTS(SELECT 1 FROM booking_seats mine JOIN tickets t ON t.seat_id=mine.seat_id AND t.showtime_id=b.showtime_id AND t.booking_id<>bid WHERE mine.booking_id=bid)
    THEN RAISE EXCEPTION 'Another booking claims this showtime seat' USING ERRCODE='23514'; END IF;
    IF EXISTS(SELECT 1 FROM booking_seats bs JOIN seats s ON s.id=bs.seat_id JOIN showtimes st ON st.id=b.showtime_id WHERE bs.booking_id=bid AND (s.room_id<>st.room_id OR s.status<>'AVAILABLE')) THEN
     RAISE EXCEPTION 'Booked seat no longer available in its room' USING ERRCODE='23514';
    END IF;
    IF b.discount_amount>0 AND NOT EXISTS(
      SELECT 1 FROM voucher_usages x JOIN user_vouchers u ON u.id=x.user_voucher_id JOIN vouchers v ON v.id=u.voucher_id
      WHERE x.booking_id=bid AND x.status='RESERVED' AND x.expires_at>now()
      AND u.user_id=b.user_id AND v.code=b.voucher_code AND x.original_amount=seat_total AND x.discount_amount=b.discount_amount
      AND x.final_amount=seat_total-b.discount_amount
      AND (NOT EXISTS(SELECT 1 FROM voucher_branches z WHERE z.voucher_id=v.id) OR EXISTS(SELECT 1 FROM voucher_branches z WHERE z.voucher_id=v.id AND z.branch_id=branch))
    ) THEN RAISE EXCEPTION 'Voucher reservation mismatch' USING ERRCODE='23514'; END IF;
    IF b.concession_amount>0 AND NOT EXISTS(
      SELECT 1 FROM concession_orders o WHERE o.booking_id=bid AND o.status='RESERVED' AND o.total=b.concession_amount
      AND o.total=(SELECT coalesce(sum(i.unit_price*i.quantity),0) FROM concession_order_items i WHERE i.booking_id=bid)
    ) THEN RAISE EXCEPTION 'Concession reservation mismatch' USING ERRCODE='23514'; END IF;
    RETURN branch;
   END; $payable$`,
   `CREATE OR REPLACE FUNCTION cinema_guard_payment() RETURNS trigger LANGUAGE plpgsql AS $payment$
   DECLARE expected numeric;
   BEGIN
    IF TG_OP='UPDATE' THEN
     IF (NEW.id,NEW.booking_id,NEW.amount) IS DISTINCT FROM (OLD.id,OLD.booking_id,OLD.amount) THEN
      RAISE EXCEPTION 'Payment identity or amount is immutable' USING ERRCODE='23514';
     END IF;
     IF OLD.status='COMPLETED' THEN
      IF (NEW.status,NEW.payment_method,NEW.transaction_id) IS DISTINCT FROM (OLD.status,OLD.payment_method,OLD.transaction_id) THEN
       RAISE EXCEPTION 'Completed payment is immutable' USING ERRCODE='23514';
      END IF;
      RETURN NEW;
     END IF;
     IF OLD.status<>'PENDING' AND NEW.status IS DISTINCT FROM OLD.status THEN
      RAISE EXCEPTION 'Terminal payment cannot be completed' USING ERRCODE='23514';
     END IF;
     IF NEW.status=OLD.status THEN RETURN NEW; END IF;
    END IF;
    IF NEW.status IN ('PENDING','COMPLETED') THEN
     PERFORM cinema_assert_payable(NEW.booking_id);
     SELECT total_amount INTO STRICT expected FROM bookings WHERE id=NEW.booking_id;
     IF NEW.amount<>expected THEN RAISE EXCEPTION 'Payment amount mismatch' USING ERRCODE='23514'; END IF;
    END IF;
    IF NEW.status='COMPLETED' AND (NEW.payment_method NOT IN ('CASH','BANK_TRANSFER') OR NEW.payment_method IS NULL) THEN
     RAISE EXCEPTION 'Unsupported payment method for new completion' USING ERRCODE='23514';
    END IF;
    IF NEW.status='COMPLETED' AND EXISTS(SELECT 1 FROM bookings b WHERE b.id=NEW.booking_id AND b.booking_type='ONLINE' AND (NEW.payment_method<>'BANK_TRANSFER' OR coalesce(btrim(NEW.transaction_id),'')='')) THEN
     RAISE EXCEPTION 'Online payment requires a bank transaction reference' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
   END; $payment$`,
   `DROP TRIGGER IF EXISTS cinema_guard_payment_trigger ON payments`,
   `CREATE TRIGGER cinema_guard_payment_trigger BEFORE INSERT OR UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION cinema_guard_payment()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_checkout_amount() RETURNS trigger LANGUAGE plpgsql AS $checkout$
   BEGIN
    IF (NEW.user_id,NEW.booking_type) IS DISTINCT FROM (OLD.user_id,OLD.booking_type) THEN
     RAISE EXCEPTION 'Booking owner and type are immutable' USING ERRCODE='23514';
    END IF;
    IF (NEW.total_amount,NEW.original_amount,NEW.discount_amount,NEW.concession_amount,NEW.voucher_code,NEW.checkout_status) IS DISTINCT FROM
       (OLD.total_amount,OLD.original_amount,OLD.discount_amount,OLD.concession_amount,OLD.voucher_code,OLD.checkout_status)
       AND EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=OLD.id) THEN
     RAISE EXCEPTION 'Cannot change checkout after payment creation' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
   END; $checkout$`,
   `DROP TRIGGER IF EXISTS cinema_guard_checkout_amount_trigger ON bookings`,
   `CREATE TRIGGER cinema_guard_checkout_amount_trigger BEFORE UPDATE OF user_id,booking_type,total_amount,original_amount,discount_amount,concession_amount,voucher_code,checkout_status ON bookings FOR EACH ROW EXECUTE FUNCTION cinema_guard_checkout_amount()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_booking_payment_state() RETURNS trigger LANGUAGE plpgsql AS $state$
   BEGIN
    IF NEW.status IS NOT DISTINCT FROM OLD.status THEN RETURN NEW; END IF;
    IF OLD.status<>'PENDING' OR NEW.status NOT IN ('CONFIRMED','CANCELLED') THEN
     RAISE EXCEPTION 'Booking terminal status cannot be changed' USING ERRCODE='23514';
    END IF;
    IF NEW.status='CONFIRMED' AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=OLD.id AND p.status='COMPLETED' AND p.amount=OLD.total_amount) THEN
     RAISE EXCEPTION 'Cannot confirm an unpaid booking' USING ERRCODE='23514';
    END IF;
    IF NEW.status='CANCELLED' AND EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=OLD.id AND p.status='COMPLETED') THEN
     RAISE EXCEPTION 'Paid booking requires manual reconciliation' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
   END; $state$`,
   `DROP TRIGGER IF EXISTS cinema_guard_booking_payment_state_trigger ON bookings`,
   `CREATE TRIGGER cinema_guard_booking_payment_state_trigger BEFORE UPDATE OF status ON bookings FOR EACH ROW EXECUTE FUNCTION cinema_guard_booking_payment_state()`,
   // Preserve historical seeded tickets that predate booking_seats; all new
   // checkout tickets must match their authoritative seat snapshots.
   `CREATE OR REPLACE FUNCTION cinema_guard_paid_ticket() RETURNS trigger LANGUAGE plpgsql AS $ticket$
   BEGIN
    IF EXISTS(SELECT 1 FROM booking_seats WHERE booking_id=NEW.booking_id) AND NOT EXISTS(
     SELECT 1 FROM bookings b JOIN booking_seats bs ON bs.booking_id=b.id AND bs.seat_id=NEW.seat_id
     JOIN payments p ON p.booking_id=b.id AND p.status='COMPLETED' AND p.amount=b.total_amount
     WHERE b.id=NEW.booking_id AND b.showtime_id=NEW.showtime_id AND b.status='CONFIRMED'
    ) THEN RAISE EXCEPTION 'Ticket must match paid booking seat' USING ERRCODE='23514'; END IF;
    RETURN NEW;
   END; $ticket$`,
   `DROP TRIGGER IF EXISTS cinema_guard_paid_ticket_trigger ON tickets`,
   `CREATE TRIGGER cinema_guard_paid_ticket_trigger BEFORE INSERT ON tickets FOR EACH ROW EXECUTE FUNCTION cinema_guard_paid_ticket()`,
   `CREATE OR REPLACE FUNCTION cinema_finalize_paid_booking(bid text) RETURNS integer LANGUAGE plpgsql AS $finalize$
   DECLARE b bookings%ROWTYPE; n int; expected int;
   BEGIN
    SELECT * INTO STRICT b FROM bookings WHERE id=bid FOR UPDATE;
    IF b.status NOT IN ('PENDING','CONFIRMED') OR NOT EXISTS(SELECT 1 FROM payments p WHERE p.booking_id=bid AND p.status='COMPLETED' AND p.amount=b.total_amount)
    THEN RAISE EXCEPTION 'Cannot finalize unpaid or cancelled booking' USING ERRCODE='23514'; END IF;
    SELECT count(*) INTO expected FROM booking_seats WHERE booking_id=bid;
    IF expected<1 THEN RAISE EXCEPTION 'No authoritative booking seats' USING ERRCODE='23514'; END IF;
    IF b.status='PENDING' THEN UPDATE bookings SET status='CONFIRMED',updated_at=now() WHERE id=bid; END IF;
    INSERT INTO tickets(id,booking_id,showtime_id,seat_id,status,created_at)
      SELECT gen_random_uuid()::text,bid,b.showtime_id,bs.seat_id,'UNUSED',now() FROM booking_seats bs
      WHERE bs.booking_id=bid ORDER BY bs.seat_id ON CONFLICT(showtime_id,seat_id) DO NOTHING;
    GET DIAGNOSTICS n=ROW_COUNT;
    IF (SELECT count(*) FROM tickets t WHERE t.booking_id=bid)<>expected
     OR EXISTS(SELECT 1 FROM booking_seats bs WHERE bs.booking_id=bid AND NOT EXISTS(SELECT 1 FROM tickets t WHERE t.booking_id=bid AND t.showtime_id=b.showtime_id AND t.seat_id=bs.seat_id))
    THEN RAISE EXCEPTION 'Ticket seat conflict; payment requires reconciliation' USING ERRCODE='23514'; END IF;
    RETURN n;
   END; $finalize$`,
   `CREATE TABLE IF NOT EXISTS cinema_payment_delivery_retries (
    event_id bigint PRIMARY KEY REFERENCES outbox_events(id) ON DELETE CASCADE,
    attempts int NOT NULL CHECK(attempts BETWEEN 1 AND 5),
    next_attempt_at timestamptz NOT NULL)`,
   `CREATE TABLE IF NOT EXISTS cinema_payment_reviews (
    transaction_id text PRIMARY KEY, booking_id text REFERENCES bookings(id), amount numeric(16,2) NOT NULL,
    reason text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
    status text NOT NULL DEFAULT 'OPEN' CHECK(status IN ('OPEN','RESOLVED')))`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaPaymentIntegrity(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   "DROP TRIGGER IF EXISTS cinema_guard_paid_ticket_trigger ON tickets",
   "DROP TRIGGER IF EXISTS cinema_guard_booking_payment_state_trigger ON bookings",
   "DROP TRIGGER IF EXISTS cinema_guard_checkout_amount_trigger ON bookings",
   "DROP TRIGGER IF EXISTS cinema_guard_payment_trigger ON payments",
   "DROP TRIGGER IF EXISTS cinema_guard_seat_claim_trigger ON booking_seats",
   "DROP FUNCTION IF EXISTS cinema_guard_paid_ticket(),cinema_guard_checkout_amount(),cinema_guard_booking_payment_state(),cinema_guard_payment(),cinema_assert_payable(text),cinema_guard_seat_claim(),cinema_finalize_paid_booking(text)",
   "DROP VIEW IF EXISTS cinema_branch_tickets,cinema_branch_payments",
   "DROP TABLE IF EXISTS cinema_payment_reviews,cinema_payment_delivery_retries",
   "DROP INDEX IF EXISTS cinema_payment_booking_uq,cinema_payment_transaction_uq,cinema_booking_seats_seat_idx,cinema_booking_showtime_state_idx",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
