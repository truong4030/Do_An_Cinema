package datastore
import("context";"github.com/uptrace/bun")

func CreateCinemaActivation(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout='10s'`,
   `CREATE TABLE IF NOT EXISTS cinema_branch_activations(branch_id text PRIMARY KEY REFERENCES cinema_branches(id),activated_by text NOT NULL,activated_at timestamptz NOT NULL DEFAULT clock_timestamp())`,
   `ALTER TABLE cinema_branches DROP CONSTRAINT IF EXISTS cinema_phase_one_gate`,
   `DO $gate$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='cinema_branches'::regclass AND conname='cinema_activation_status_gate') THEN ALTER TABLE cinema_branches ADD CONSTRAINT cinema_activation_status_gate CHECK((id='00000000-0000-4000-8000-000000000001' AND code='HQ001' AND status='ACTIVE') OR (id<>'00000000-0000-4000-8000-000000000001' AND code<>'HQ001' AND status IN ('DRAFT','ACTIVE'))); END IF; END; $gate$`,
   `CREATE OR REPLACE FUNCTION cinema_guard_activation() RETURNS trigger LANGUAGE plpgsql AS $gate$ BEGIN
 IF TG_OP='INSERT' THEN IF NEW.id<>'00000000-0000-4000-8000-000000000001' AND NEW.status<>'DRAFT' THEN RAISE EXCEPTION 'New cinemas must be DRAFT'; END IF; RETURN NEW; END IF;
 IF NEW.status IS DISTINCT FROM OLD.status THEN
 IF OLD.status<>'DRAFT' OR NEW.status<>'ACTIVE' OR NOT EXISTS(SELECT 1 FROM cinema_branch_activations WHERE branch_id=NEW.id) THEN RAISE EXCEPTION 'Use validated cinema activation' USING ERRCODE='23514'; END IF; END IF; RETURN NEW; END; $gate$`,
   `DROP TRIGGER IF EXISTS cinema_guard_activation_trigger ON cinema_branches`,
   `CREATE TRIGGER cinema_guard_activation_trigger BEFORE INSERT OR UPDATE OF status ON cinema_branches FOR EACH ROW EXECUTE FUNCTION cinema_guard_activation()`,
   activationReadiness,
   `CREATE OR REPLACE FUNCTION cinema_activate_branch(bid text,actor text) RETURNS void LANGUAGE plpgsql AS $activate$
 DECLARE problems text[]; bs text;
 BEGIN
 SELECT status INTO STRICT bs FROM cinema_branches WHERE id=bid FOR UPDATE;
 IF NOT EXISTS(SELECT 1 FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=actor AND upper(u.status)='ACTIVE' AND r.name='admin') THEN RAISE EXCEPTION 'Admin required'; END IF;
 IF bs='ACTIVE' THEN RETURN; END IF;
 PERFORM id FROM movies WHERE id IN (SELECT st.movie_id FROM showtimes st JOIN rooms r ON r.id=st.room_id WHERE r.branch_id=bid AND st.status='PREPARED') ORDER BY id FOR SHARE;
 problems:=cinema_activation_blockers(bid);
 IF cardinality(problems)>0 THEN RAISE EXCEPTION 'Activation blocked: %',array_to_string(problems,'; ') USING ERRCODE='23514'; END IF;
 INSERT INTO cinema_branch_activations(branch_id,activated_by) VALUES(bid,actor);
 UPDATE cinema_branches SET status='ACTIVE',updated_at=now() WHERE id=bid;
 UPDATE rooms SET status='ACTIVE',updated_at=now() WHERE branch_id=bid;
 UPDATE showtimes SET status='SCHEDULED',updated_at=now() WHERE room_id IN (SELECT id FROM rooms WHERE branch_id=bid) AND status='PREPARED';
 END; $activate$`,
   beginOperations,assetGuard,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaActivation(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
 for _,q:=range []string{"DROP TRIGGER IF EXISTS cinema_guard_activation_trigger ON cinema_branches","DROP FUNCTION IF EXISTS cinema_begin_operations(text,text,text),cinema_activate_branch(text,text),cinema_activation_blockers(text),cinema_guard_activation()","DROP TABLE IF EXISTS cinema_branch_activations"}{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
 return nil
 })
}

const assetGuard=`CREATE OR REPLACE FUNCTION cinema_guard_unopened_assets() RETURNS trigger LANGUAGE plpgsql AS $assets$
   DECLARE old_bid text; new_bid text; bid text; bs text; expected text; dur int; rt text; rs text;
   BEGIN
    -- Promoted cinemas have explicit operational rules; original promotion path remains below.
    IF TG_TABLE_NAME='rooms' THEN
      IF TG_OP='INSERT' THEN bid:=NEW.branch_id; ELSE bid:=OLD.branch_id; END IF;
    ELSE
      IF TG_OP='INSERT' THEN SELECT branch_id INTO bid FROM rooms WHERE id=NEW.room_id;
      ELSE SELECT branch_id INTO bid FROM rooms WHERE id=OLD.room_id; END IF;
    END IF;
    `+operationsGuard+`
    IF bid<>'00000000-0000-4000-8000-000000000001' AND EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=bid AND completed_at IS NOT NULL) THEN
      SELECT status INTO STRICT bs FROM cinema_branches WHERE id=bid FOR UPDATE;
      IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Preserve promoted asset history' USING ERRCODE='23514'; END IF;
      IF TG_TABLE_NAME='rooms' THEN
        IF TG_OP='UPDATE' AND bs='ACTIVE' AND NEW.status='ACTIVE' AND OLD.status='INACTIVE'
          AND (to_jsonb(NEW)-'status'-'updated_at')=(to_jsonb(OLD)-'status'-'updated_at')
          AND EXISTS(SELECT 1 FROM cinema_branch_activations WHERE branch_id=bid)
        THEN RETURN NEW; END IF;
        RAISE EXCEPTION 'Promoted room layout is immutable' USING ERRCODE='23514';
      ELSIF TG_TABLE_NAME='seats' THEN
        IF TG_OP='UPDATE' AND (to_jsonb(NEW)-'status'-'updated_at')=(to_jsonb(OLD)-'status'-'updated_at')
         AND NEW.status IN ('AVAILABLE','MAINTENANCE','BLOCKED')
         AND NOT EXISTS(SELECT 1 FROM booking_seats x JOIN bookings b ON b.id=x.booking_id JOIN showtimes st ON st.id=b.showtime_id WHERE x.seat_id=OLD.id AND b.status IN ('PENDING','CONFIRMED') AND st.end_time>clock_timestamp())
         AND NOT EXISTS(SELECT 1 FROM tickets t JOIN showtimes st ON st.id=t.showtime_id WHERE t.seat_id=OLD.id AND st.end_time>clock_timestamp())
        THEN RETURN NEW; END IF;
        RAISE EXCEPTION 'Seat has live claims or layout change' USING ERRCODE='23514';
      ELSE
        expected:=CASE WHEN bs='ACTIVE' THEN 'SCHEDULED' ELSE 'PREPARED' END;
        IF TG_OP='UPDATE' THEN
          IF (to_jsonb(NEW)-'status'-'updated_at')<>(to_jsonb(OLD)-'status'-'updated_at') THEN RAISE EXCEPTION 'Cannot rewrite promoted schedule' USING ERRCODE='23514'; END IF;
          IF NEW.status='CANCELED' AND OLD.status IN ('PREPARED','SCHEDULED') AND NOT EXISTS(SELECT 1 FROM bookings WHERE showtime_id=OLD.id) AND NOT EXISTS(SELECT 1 FROM tickets WHERE showtime_id=OLD.id) THEN RETURN NEW; END IF;
          IF bs='ACTIVE' AND OLD.status='PREPARED' AND NEW.status='SCHEDULED' AND NEW.start_time>clock_timestamp() AND EXISTS(SELECT 1 FROM cinema_branch_activations WHERE branch_id=bid) THEN RETURN NEW; END IF;
          RAISE EXCEPTION 'Cannot change this schedule status' USING ERRCODE='23514';
        END IF;
        SELECT duration INTO dur FROM movies WHERE id=NEW.movie_id AND status IN ('SHOWING','UPCOMING') FOR SHARE;
        SELECT room_type,status INTO rt,rs FROM rooms WHERE id=NEW.room_id AND branch_id=bid;
        IF NEW.status<>expected OR (bs='ACTIVE' AND rs<>'ACTIVE') OR (bs='DRAFT' AND rs<>'INACTIVE') OR dur IS NULL OR dur NOT BETWEEN 1 AND 600 OR NEW.start_time<=clock_timestamp() OR NEW.end_time<>NEW.start_time+dur*interval '1 minute' OR NEW.format NOT IN ('2D','3D','IMAX') OR (rt='IMAX')<>(NEW.format='IMAX') OR NEW.base_price NOT BETWEEN 2 AND 10000000 OR mod(NEW.base_price,2)<>0
        OR NOT EXISTS(SELECT 1 FROM seats WHERE room_id=NEW.room_id AND status='AVAILABLE')
        OR EXISTS(SELECT 1 FROM showtimes st WHERE st.room_id=NEW.room_id AND st.status IN ('PREPARED','SCHEDULED','ONGOING') AND st.start_time<NEW.end_time+interval '15 minutes' AND NEW.start_time<st.end_time+interval '15 minutes')
        THEN RAISE EXCEPTION 'Invalid operational showtime' USING ERRCODE='23514'; END IF;
        RETURN NEW;
      END IF;
    END IF;
    IF TG_OP<>'INSERT' THEN
     IF TG_TABLE_NAME='rooms' THEN old_bid:=OLD.branch_id;
     ELSE
      SELECT branch_id INTO old_bid FROM rooms WHERE id=OLD.room_id;
      -- Cascading deletion from a room already removed is safe: the parent
      -- guard rejects deletion of every nonlegacy room before the cascade.
      IF NOT FOUND AND TG_OP='DELETE' THEN RETURN OLD; END IF;
      IF old_bid IS NULL THEN RAISE EXCEPTION 'Asset without parent room' USING ERRCODE='23514'; END IF;
     END IF;
     IF old_bid<>'00000000-0000-4000-8000-000000000001' THEN
      RAISE EXCEPTION 'Promoted assets are frozen until activation phase' USING ERRCODE='23514';
     END IF;
    END IF;
    IF TG_OP='DELETE' THEN RETURN OLD; END IF;
    IF TG_TABLE_NAME='rooms' THEN new_bid:=NEW.branch_id;
    ELSE SELECT branch_id INTO STRICT new_bid FROM rooms WHERE id=NEW.room_id; END IF;
    IF TG_OP='UPDATE' AND new_bid IS DISTINCT FROM old_bid THEN
     RAISE EXCEPTION 'Cannot move an asset across branches' USING ERRCODE='23514';
    END IF;
    IF new_bid<>'00000000-0000-4000-8000-000000000001' THEN
     IF TG_OP<>'INSERT' OR NOT EXISTS(SELECT 1 FROM cinema_branch_promotions p JOIN cinema_branch_preparations s ON s.branch_id=p.branch_id JOIN cinema_branches b ON b.id=p.branch_id WHERE p.branch_id=new_bid AND p.completed_at IS NULL AND b.status='DRAFT') THEN
      RAISE EXCEPTION 'Only a sealed promotion may insert unopened assets' USING ERRCODE='23514';
     END IF;
     IF TG_TABLE_NAME='rooms' THEN
      IF NEW.status<>'INACTIVE' OR NOT EXISTS(SELECT 1 FROM cinema_setup_rooms d WHERE d.branch_id=new_bid AND d.id=NEW.id AND d.room_number=NEW.room_number AND d.room_type=NEW.room_type AND d.capacity=NEW.capacity)
      THEN RAISE EXCEPTION 'Room differs from prepared configuration' USING ERRCODE='23514'; END IF;
     ELSIF TG_TABLE_NAME='seats' THEN
      IF NOT EXISTS(SELECT 1 FROM cinema_setup_seats d WHERE d.branch_id=new_bid AND d.id=NEW.id AND d.room_id=NEW.room_id AND d.row_number=NEW.row_number AND d.seat_number=NEW.seat_number AND d.seat_type=NEW.seat_type AND d.status=NEW.status)
      THEN RAISE EXCEPTION 'Seat differs from prepared configuration' USING ERRCODE='23514'; END IF;
     ELSE
      IF NEW.status<>'PREPARED' OR NOT EXISTS(SELECT 1 FROM cinema_setup_showtimes d WHERE d.branch_id=new_bid AND d.id=NEW.id AND d.room_id=NEW.room_id AND d.movie_id=NEW.movie_id AND d.start_time=NEW.start_time AND d.end_time=NEW.end_time AND d.format=NEW.format AND d.base_price=NEW.base_price)
      THEN RAISE EXCEPTION 'Showtime differs from prepared configuration' USING ERRCODE='23514'; END IF;
     END IF;
    END IF;
    RETURN NEW;
   END; $assets$`

const activationReadiness=`CREATE OR REPLACE FUNCTION cinema_activation_blockers(bid text) RETURNS text[] LANGUAGE plpgsql AS $ready$
 DECLARE a text[]:=ARRAY[]::text[]; bstatus text;
 BEGIN
 SELECT status INTO bstatus FROM cinema_branches WHERE id=bid;
 IF bstatus IS DISTINCT FROM 'DRAFT' THEN RETURN ARRAY['Chi nhánh không ở trạng thái DRAFT']; END IF;
 IF NOT EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=bid AND completed_at IS NOT NULL) THEN RETURN ARRAY['Cần chuyển dữ liệu vận hành trước']; END IF;
 IF NOT EXISTS(SELECT 1 FROM rooms WHERE branch_id=bid) OR EXISTS(SELECT 1 FROM rooms r WHERE r.branch_id=bid AND (r.status<>'INACTIVE' OR r.capacity<>(SELECT count(*) FROM seats WHERE room_id=r.id) OR NOT EXISTS(SELECT 1 FROM seats WHERE room_id=r.id AND status='AVAILABLE') OR NOT EXISTS(SELECT 1 FROM cinema_room_branches x WHERE x.room_id=r.id AND x.branch_id=bid))) THEN a:=array_append(a,'Phòng hoặc sơ đồ ghế chưa hợp lệ'); END IF;
 IF NOT EXISTS(SELECT 1 FROM showtimes st JOIN rooms r ON r.id=st.room_id WHERE r.branch_id=bid AND st.status='PREPARED' AND st.start_time>clock_timestamp()) THEN a:=array_append(a,'Chưa có suất chiếu tương lai'); END IF;
 IF EXISTS(SELECT 1 FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN movies m ON m.id=st.movie_id WHERE r.branch_id=bid AND st.status='PREPARED' AND (st.start_time<=clock_timestamp() OR m.status NOT IN ('SHOWING','UPCOMING') OR m.duration NOT BETWEEN 1 AND 600 OR st.end_time<>st.start_time+m.duration*interval '1 minute' OR st.format NOT IN ('2D','3D','IMAX') OR (r.room_type='IMAX')<>(st.format='IMAX') OR st.base_price NOT BETWEEN 2 AND 10000000 OR mod(st.base_price,2)<>0)) THEN a:=array_append(a,'Hủy lịch quá hạn hoặc sai cấu hình; tạo lịch mới với giá nguyên chẵn'); END IF;
 IF EXISTS(SELECT 1 FROM showtimes x JOIN showtimes y ON x.room_id=y.room_id AND x.id<y.id JOIN rooms r ON r.id=x.room_id WHERE r.branch_id=bid AND x.status='PREPARED' AND y.status='PREPARED' AND x.start_time<y.end_time+interval '15 minutes' AND y.start_time<x.end_time+interval '15 minutes') THEN a:=array_append(a,'Lịch chiếu trùng phòng'); END IF;
 IF NOT EXISTS(SELECT 1 FROM cinema_staff_scope sa JOIN users u ON u.id=sa.user_id JOIN roles r ON r.id=u.role_id WHERE sa.branch_id=bid AND upper(u.status)='ACTIVE' AND r.name IN ('manager_staff','ticket_staff') AND EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='pos_sell') AND EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='payment_process')) THEN a:=array_append(a,'Chưa phân công nhân viên có quyền bán vé và thanh toán'); END IF;
 IF NOT EXISTS(SELECT 1 FROM cinema_staff_scope sa JOIN users u ON u.id=sa.user_id JOIN roles r ON r.id=u.role_id JOIN role_permissions rp ON rp.role_id=r.id JOIN permissions p ON p.id=rp.permission_id WHERE sa.branch_id=bid AND upper(u.status)='ACTIVE' AND r.name IN ('manager_staff','ticket_staff') AND p.code='concession_fulfill') THEN a:=array_append(a,'Chưa phân công nhân viên giao bỏng nước'); END IF;
 IF NOT EXISTS(SELECT 1 FROM cinema_setup_inventory WHERE branch_id=bid AND enabled AND stock>0) THEN a:=array_append(a,'Chưa có bỏng nước sẵn hàng'); END IF;
 RETURN a; END; $ready$`
