package datastore

import (
	"context"
	"github.com/uptrace/bun"
)

// Existing installations only replace functions. Never reset a database,
// reconstruct a layout or activate a branch during an upgrade.
func CreateCinemaOperations(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, q := range []string{
			`SET LOCAL lock_timeout='10s'`,
			`DO $check$ BEGIN
    IF to_regclass('cinema_branch_activations') IS NULL OR
       (SELECT count(DISTINCT tgrelid) FROM pg_trigger WHERE tgname='cinema_guard_unopened_assets_trigger'
        AND tgrelid IN ('rooms'::regclass,'seats'::regclass,'showtimes'::regclass) AND tgenabled IN ('O','A'))<>3
    THEN RAISE EXCEPTION 'Install branch-activation before branch-operations'; END IF;
  END; $check$`, beginOperations, assetGuard,
		} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		return nil
	})
}

// The service obtains its actor from the verified JWT. Scope is transaction-local
// so pooled connections cannot carry credentials to the next request.
const beginOperations = `CREATE OR REPLACE FUNCTION cinema_begin_operations(bid text,actor text,perm text)
RETURNS void LANGUAGE plpgsql AS $ops$
BEGIN
 PERFORM 1 FROM cinema_branches WHERE id=bid AND status='ACTIVE' FOR UPDATE;
 IF NOT FOUND OR perm NOT IN ('room_manage','seat_manage','showtime_manage') OR perm IS NULL OR NOT EXISTS (
  SELECT 1 FROM users u JOIN roles r ON u.role_id=r.id WHERE u.id=actor AND upper(u.status)='ACTIVE'
  AND (r.name='admin' OR (r.name='manager_staff' AND
     EXISTS(SELECT 1 FROM staff_branch_assignments WHERE user_id=actor AND branch_id=bid)))
     AND EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code=perm)
 ) THEN RAISE EXCEPTION 'Operation not permitted' USING ERRCODE='42501'; END IF;
 PERFORM set_config('cinema.operations_branch',bid,true);
 PERFORM set_config('cinema.operations_permission',CASE WHEN perm='room_manage' THEN 'seat_manage' ELSE perm END,true);
END; $ops$`

// Part of the same BEFORE trigger used by activation. Without a validated
// operation the preparation, promotion and activation rules remain in force.
const operationsGuard = `
 IF nullif(current_setting('cinema.operations_branch',true),'') IS NOT NULL THEN
   IF bid IS NULL AND TG_OP='DELETE' AND TG_TABLE_NAME='seats' THEN
     -- FK cascade after an empty, checked room was deleted.
     IF pg_trigger_depth()>1 THEN RETURN OLD; END IF;
   END IF;
   IF bid IS DISTINCT FROM current_setting('cinema.operations_branch',true)
      OR current_setting('cinema.operations_permission',true) IS DISTINCT FROM
        (CASE WHEN TG_TABLE_NAME='showtimes' THEN 'showtime_manage' ELSE 'seat_manage' END)
      OR NOT EXISTS(SELECT 1 FROM cinema_branches WHERE id=bid AND status='ACTIVE')
   THEN RAISE EXCEPTION 'Invalid operation scope' USING ERRCODE='42501'; END IF;
   IF TG_OP='UPDATE' AND NEW.id<>OLD.id THEN RAISE EXCEPTION 'Immutable identity' USING ERRCODE='23514'; END IF;

   IF TG_TABLE_NAME='rooms' THEN
     IF TG_OP<>'INSERT' THEN
       IF TG_OP='DELETE' AND (EXISTS(SELECT 1 FROM showtimes WHERE room_id=OLD.id) OR
         EXISTS(SELECT 1 FROM seats s WHERE s.room_id=OLD.id AND
           (EXISTS(SELECT 1 FROM booking_seats WHERE seat_id=s.id) OR EXISTS(SELECT 1 FROM tickets WHERE seat_id=s.id))))
       THEN RAISE EXCEPTION 'Room history' USING ERRCODE='23514'; END IF;
       IF TG_OP='DELETE' THEN RETURN OLD; END IF;
       IF (NEW.room_number,NEW.room_type,NEW.capacity) IS DISTINCT FROM (OLD.room_number,OLD.room_type,OLD.capacity)
          AND EXISTS(SELECT 1 FROM showtimes WHERE room_id=OLD.id AND status<>'CANCELED')
       THEN RAISE EXCEPTION 'Room layout has schedules' USING ERRCODE='23514'; END IF;
       IF NEW.status<>OLD.status AND NEW.status<>'ACTIVE' AND EXISTS(
         SELECT 1 FROM showtimes WHERE room_id=OLD.id AND status IN ('SCHEDULED','ONGOING') AND end_time>clock_timestamp())
       THEN RAISE EXCEPTION 'Room in use' USING ERRCODE='23514'; END IF;
     END IF;
     IF NEW.branch_id IS DISTINCT FROM bid OR NEW.status NOT IN ('ACTIVE','MAINTENANCE','INACTIVE')
       OR NEW.room_type NOT IN ('STANDARD','VIP','IMAX') OR NEW.capacity NOT BETWEEN 1 AND 500 OR NEW.room_number NOT BETWEEN 1 AND 9999
     THEN RAISE EXCEPTION 'Invalid room' USING ERRCODE='23514'; END IF;

   ELSIF TG_TABLE_NAME='seats' THEN
     IF TG_OP='UPDATE' AND NEW.room_id<>OLD.room_id THEN RAISE EXCEPTION 'Immutable seat room' USING ERRCODE='23514'; END IF;
     IF TG_OP<>'UPDATE' OR (NEW.row_number,NEW.seat_number,NEW.seat_type) IS DISTINCT FROM (OLD.row_number,OLD.seat_number,OLD.seat_type) THEN
       IF ((TG_OP<>'UPDATE' OR (NEW.row_number,NEW.seat_number) IS DISTINCT FROM (OLD.row_number,OLD.seat_number))
           AND EXISTS(SELECT 1 FROM showtimes WHERE room_id=coalesce(NEW.room_id,OLD.room_id) AND status<>'CANCELED'))
         OR (TG_OP<>'INSERT' AND (EXISTS(SELECT 1 FROM booking_seats WHERE seat_id=OLD.id) OR EXISTS(SELECT 1 FROM tickets WHERE seat_id=OLD.id)))
       THEN RAISE EXCEPTION 'Seat layout in use' USING ERRCODE='23514'; END IF;
     END IF;
     IF TG_OP='DELETE' THEN RETURN OLD; END IF;
     IF NEW.status NOT IN ('AVAILABLE','BLOCKED','MAINTENANCE') OR NEW.seat_type NOT IN ('REGULAR','VIP','COUPLE')
       OR EXISTS(SELECT 1 FROM booking_seats x JOIN bookings b ON b.id=x.booking_id JOIN showtimes st ON st.id=b.showtime_id
          WHERE x.seat_id=NEW.id AND b.status IN ('PENDING','CONFIRMED') AND st.end_time>clock_timestamp())
       OR EXISTS(SELECT 1 FROM tickets t JOIN showtimes st ON st.id=t.showtime_id WHERE t.seat_id=NEW.id AND st.end_time>clock_timestamp())
     THEN RAISE EXCEPTION 'Invalid seat or live claim' USING ERRCODE='23514'; END IF;

   ELSE
     IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Cancel instead of deleting' USING ERRCODE='23514'; END IF;
     IF TG_OP='UPDATE' THEN
       IF OLD.status<>'SCHEDULED' OR OLD.start_time<=clock_timestamp() OR EXISTS(SELECT 1 FROM bookings WHERE showtime_id=OLD.id)
         OR EXISTS(SELECT 1 FROM tickets WHERE showtime_id=OLD.id)
       THEN RAISE EXCEPTION 'Schedule in use' USING ERRCODE='23514'; END IF;
       IF NEW.status='CANCELED' AND (to_jsonb(NEW)-'status'-'updated_at')=(to_jsonb(OLD)-'status'-'updated_at') THEN RETURN NEW; END IF;
     END IF;
     SELECT duration INTO dur FROM movies WHERE id=NEW.movie_id AND status IN ('SHOWING','UPCOMING') FOR SHARE;
     SELECT room_type,status INTO rt,rs FROM rooms r WHERE id=NEW.room_id AND branch_id=bid AND capacity=(SELECT count(*) FROM seats WHERE room_id=r.id);
     IF rs IS DISTINCT FROM 'ACTIVE' OR dur IS NULL OR dur NOT BETWEEN 1 AND 600 OR NEW.status<>'SCHEDULED'
        OR NEW.start_time<=clock_timestamp() OR NEW.start_time<>date_trunc('minute',NEW.start_time)
        OR NEW.end_time<>NEW.start_time+dur*interval '1 minute' OR NEW.format NOT IN ('2D','3D','IMAX')
        OR (rt='IMAX')<>(NEW.format='IMAX') OR NEW.base_price NOT BETWEEN 2 AND 10000000 OR mod(NEW.base_price,2)<>0
        OR NOT EXISTS(SELECT 1 FROM seats WHERE room_id=NEW.room_id AND status='AVAILABLE')
        OR EXISTS(SELECT 1 FROM showtimes st WHERE st.room_id=NEW.room_id AND st.id<>NEW.id AND st.status IN ('PREPARED','SCHEDULED','ONGOING')
           AND st.start_time<NEW.end_time+interval '15 minutes' AND NEW.start_time<st.end_time+interval '15 minutes')
     THEN RAISE EXCEPTION 'Invalid operational schedule' USING ERRCODE='23514'; END IF;
   END IF;
   RETURN NEW;
 END IF;
`
