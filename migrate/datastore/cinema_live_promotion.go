package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// Phase 6B: physical promotion is explicit; the sales activation gate remains.
func CreateCinemaLivePromotion(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout='10s'`,
   `ALTER TABLE rooms ADD COLUMN IF NOT EXISTS branch_id text NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001'`,
   `UPDATE rooms SET branch_id='00000000-0000-4000-8000-000000000001' WHERE branch_id IS NULL`,
   `ALTER TABLE rooms ALTER COLUMN branch_id SET DEFAULT '00000000-0000-4000-8000-000000000001', ALTER COLUMN branch_id SET NOT NULL`,
   `DO $scope$ BEGIN
     IF EXISTS(SELECT 1 FROM rooms r LEFT JOIN cinema_room_branches m ON m.room_id=r.id WHERE m.room_id IS NULL OR m.branch_id<>r.branch_id)
     THEN RAISE EXCEPTION 'Room mapping mismatch; review before promotion'; END IF;
     IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='rooms'::regclass AND conname='cinema_rooms_branch_fk') THEN
      ALTER TABLE rooms ADD CONSTRAINT cinema_rooms_branch_fk FOREIGN KEY(branch_id) REFERENCES cinema_branches(id);
     END IF;
     IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='rooms'::regclass AND conname='cinema_rooms_id_branch_key') THEN
      ALTER TABLE rooms ADD CONSTRAINT cinema_rooms_id_branch_key UNIQUE(id,branch_id);
     END IF;
     IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='cinema_room_branches'::regclass AND conname='cinema_room_mapping_match_fk') THEN
      ALTER TABLE cinema_room_branches ADD CONSTRAINT cinema_room_mapping_match_fk FOREIGN KEY(room_id,branch_id) REFERENCES rooms(id,branch_id) ON DELETE CASCADE;
     END IF;
    END; $scope$`,
   `CREATE UNIQUE INDEX IF NOT EXISTS cinema_rooms_branch_number_uq ON rooms(branch_id,room_number)`,
   // Drop only legacy uniqueness on the exact room_number column.
   `DO $unique$ DECLARE c record; n smallint; BEGIN
    SELECT attnum INTO STRICT n FROM pg_attribute WHERE attrelid='rooms'::regclass AND attname='room_number' AND NOT attisdropped;
    FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='rooms'::regclass AND contype='u' AND conkey=ARRAY[n] LOOP
      EXECUTE format('ALTER TABLE rooms DROP CONSTRAINT %I',c.conname);
    END LOOP;
    FOR c IN SELECT i.indexrelid::regclass AS idx FROM pg_index i WHERE i.indrelid='rooms'::regclass AND i.indisunique AND NOT i.indisprimary AND i.indnkeyatts=1 AND i.indkey[0]=n AND i.indexprs IS NULL AND i.indpred IS NULL AND NOT EXISTS(SELECT 1 FROM pg_constraint k WHERE k.conindid=i.indexrelid) LOOP
      EXECUTE format('DROP INDEX %s',c.idx);
    END LOOP;
   END; $unique$`,
   `ALTER TABLE cinema_room_branches DROP CONSTRAINT IF EXISTS cinema_room_phase_one_gate`,
   `CREATE TABLE IF NOT EXISTS cinema_branch_promotions (
    branch_id text PRIMARY KEY REFERENCES cinema_branches(id),
    promoted_by text NOT NULL, promoted_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    room_count int NOT NULL CHECK(room_count>0), seat_count int NOT NULL CHECK(seat_count>0),
    showtime_count int NOT NULL CHECK(showtime_count>0),
    CHECK(branch_id<>'00000000-0000-4000-8000-000000000001'))`,
   // An unopened branch is immutable in the live tables. Only the promotion
   // transaction may insert assets, while its manifest is incomplete.
   `CREATE OR REPLACE FUNCTION cinema_guard_unopened_assets() RETURNS trigger LANGUAGE plpgsql AS $assets$
   DECLARE old_bid text; new_bid text;
   BEGIN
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
   END; $assets$`,
   `CREATE OR REPLACE FUNCTION cinema_guard_room_mapping() RETURNS trigger LANGUAGE plpgsql AS $mapping$
   BEGIN
    IF TG_OP='UPDATE' AND (NEW.room_id IS DISTINCT FROM OLD.room_id OR NEW.branch_id IS DISTINCT FROM OLD.branch_id) THEN
     RAISE EXCEPTION 'Room mapping is immutable' USING ERRCODE='23514';
    END IF;
    IF TG_OP='DELETE' THEN
     IF EXISTS(SELECT 1 FROM rooms WHERE id=OLD.room_id) THEN
      RAISE EXCEPTION 'Cannot remove mapping of an existing room' USING ERRCODE='23514';
     END IF;
     RETURN OLD;
    END IF;
    RETURN NEW;
   END; $mapping$`,
   `DROP TRIGGER IF EXISTS cinema_guard_room_mapping_trigger ON cinema_room_branches`,
   `CREATE TRIGGER cinema_guard_room_mapping_trigger BEFORE UPDATE OR DELETE ON cinema_room_branches FOR EACH ROW EXECUTE FUNCTION cinema_guard_room_mapping()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_promotion_seal() RETURNS trigger LANGUAGE plpgsql AS $seal$
   BEGIN
    PERFORM 1 FROM cinema_branches WHERE id=OLD.branch_id FOR UPDATE;
    IF EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=OLD.branch_id) THEN
     RAISE EXCEPTION 'Promoted preparation cannot be reopened' USING ERRCODE='23514';
    END IF;
    IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW;
   END; $seal$`,
   `DROP TRIGGER IF EXISTS cinema_guard_promotion_seal_trigger ON cinema_branch_preparations`,
   `CREATE TRIGGER cinema_guard_promotion_seal_trigger BEFORE UPDATE OR DELETE ON cinema_branch_preparations FOR EACH ROW EXECUTE FUNCTION cinema_guard_promotion_seal()`,
   `CREATE OR REPLACE FUNCTION cinema_guard_promotion_manifest() RETURNS trigger LANGUAGE plpgsql AS $manifest$
   BEGIN
    IF TG_OP='DELETE' THEN
     RAISE EXCEPTION 'Promotion manifest cannot be deleted' USING ERRCODE='23514';
    END IF;
    IF OLD.completed_at IS NOT NULL OR NEW.completed_at IS NULL OR
       (NEW.branch_id,NEW.promoted_by,NEW.promoted_at,NEW.room_count,NEW.seat_count,NEW.showtime_count) IS DISTINCT FROM
       (OLD.branch_id,OLD.promoted_by,OLD.promoted_at,OLD.room_count,OLD.seat_count,OLD.showtime_count)
    THEN RAISE EXCEPTION 'Promotion manifest is immutable' USING ERRCODE='23514'; END IF;
    RETURN NEW;
   END; $manifest$`,
   `DROP TRIGGER IF EXISTS cinema_guard_promotion_manifest_trigger ON cinema_branch_promotions`,
   `CREATE TRIGGER cinema_guard_promotion_manifest_trigger BEFORE UPDATE OR DELETE ON cinema_branch_promotions FOR EACH ROW EXECUTE FUNCTION cinema_guard_promotion_manifest()`,
   `CREATE OR REPLACE FUNCTION cinema_promote_prepared_branch(bid text,actor text) RETURNS void LANGUAGE plpgsql AS $promote$
   DECLARE rc int; sc int; tc int; st text;
   BEGIN
    SELECT status INTO STRICT st FROM cinema_branches WHERE id=bid FOR UPDATE;
    IF st<>'DRAFT' OR bid='00000000-0000-4000-8000-000000000001' OR NOT EXISTS(SELECT 1 FROM cinema_branch_preparations WHERE branch_id=bid)
    THEN RAISE EXCEPTION 'Branch must be prepared and DRAFT' USING ERRCODE='23514'; END IF;
    IF EXISTS(SELECT 1 FROM cinema_branch_promotions WHERE branch_id=bid AND completed_at IS NOT NULL) THEN RETURN; END IF;
    -- Prevent concurrent movie changes during duration/status validation.
    PERFORM m.id FROM movies m WHERE m.id IN (SELECT movie_id FROM cinema_setup_showtimes WHERE branch_id=bid) ORDER BY m.id FOR SHARE;
    SELECT count(*) INTO rc FROM cinema_setup_rooms WHERE branch_id=bid;
    SELECT count(*) INTO sc FROM cinema_setup_seats WHERE branch_id=bid;
    SELECT count(*) INTO tc FROM cinema_setup_showtimes WHERE branch_id=bid;
    IF rc=0 OR sc=0 OR tc=0 OR EXISTS(SELECT 1 FROM cinema_room_plans WHERE branch_id=bid)
    OR EXISTS(SELECT 1 FROM cinema_setup_rooms r WHERE r.branch_id=bid AND (r.capacity<>(SELECT count(*) FROM cinema_setup_seats s WHERE s.branch_id=bid AND s.room_id=r.id) OR NOT EXISTS(SELECT 1 FROM cinema_setup_seats s WHERE s.branch_id=bid AND s.room_id=r.id AND s.status='AVAILABLE')))
    OR EXISTS(SELECT 1 FROM cinema_setup_showtimes t JOIN movies m ON m.id=t.movie_id JOIN cinema_setup_rooms r ON r.id=t.room_id AND r.branch_id=t.branch_id WHERE t.branch_id=bid AND (t.start_time<=now() OR m.status NOT IN ('SHOWING','UPCOMING') OR m.duration NOT BETWEEN 1 AND 600 OR t.end_time<>t.start_time+m.duration*interval '1 minute' OR (r.room_type='IMAX')<>(t.format='IMAX')))
    OR EXISTS(SELECT 1 FROM cinema_setup_showtimes a JOIN cinema_setup_showtimes b ON a.branch_id=b.branch_id AND a.room_id=b.room_id AND a.id<b.id WHERE a.branch_id=bid AND a.start_time<b.end_time+interval '15 minutes' AND b.start_time<a.end_time+interval '15 minutes')
    THEN RAISE EXCEPTION 'Preparation failed current readiness check' USING ERRCODE='23514'; END IF;
    INSERT INTO cinema_branch_promotions(branch_id,promoted_by,room_count,seat_count,showtime_count) VALUES(bid,actor,rc,sc,tc);
    INSERT INTO rooms(id,branch_id,room_number,room_type,capacity,status,created_at)
     SELECT id,branch_id,room_number,room_type,capacity,'INACTIVE',created_at FROM cinema_setup_rooms WHERE branch_id=bid ORDER BY id;
    INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status,created_at)
     SELECT id,room_id,row_number,seat_number,seat_type,status,now() FROM cinema_setup_seats WHERE branch_id=bid ORDER BY id;
    INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status,created_at)
     SELECT id,room_id,movie_id,start_time,end_time,format,base_price,'PREPARED',created_at FROM cinema_setup_showtimes WHERE branch_id=bid ORDER BY id;
    IF (SELECT count(*) FROM rooms WHERE branch_id=bid)<>rc
    OR (SELECT count(*) FROM seats s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=bid)<>sc
    OR (SELECT count(*) FROM showtimes s JOIN rooms r ON r.id=s.room_id WHERE r.branch_id=bid)<>tc
    OR (SELECT count(*) FROM cinema_room_branches WHERE branch_id=bid)<>rc
    THEN RAISE EXCEPTION 'Promoted counts mismatch'; END IF;
    UPDATE cinema_branch_promotions SET completed_at=now() WHERE branch_id=bid;
   END; $promote$`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  for _,table:=range []string{"rooms","seats","showtimes"}{
   if _,err:=tx.ExecContext(ctx,"DROP TRIGGER IF EXISTS cinema_guard_unopened_assets_trigger ON "+table);err!=nil{return err}
   if _,err:=tx.ExecContext(ctx,"CREATE TRIGGER cinema_guard_unopened_assets_trigger BEFORE INSERT OR UPDATE OR DELETE ON "+table+" FOR EACH ROW EXECUTE FUNCTION cinema_guard_unopened_assets()");err!=nil{return err}
  }
  return nil
 })
}
func DropCinemaLivePromotion(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,table:=range []string{"rooms","seats","showtimes"}{
   if _,err:=tx.ExecContext(ctx,"DROP TRIGGER IF EXISTS cinema_guard_unopened_assets_trigger ON "+table);err!=nil{return err}
  }
  for _,q:=range []string{
   "DROP TRIGGER IF EXISTS cinema_guard_promotion_seal_trigger ON cinema_branch_preparations",
   "DROP TRIGGER IF EXISTS cinema_guard_room_mapping_trigger ON cinema_room_branches",
   "DROP TRIGGER IF EXISTS cinema_guard_promotion_manifest_trigger ON cinema_branch_promotions",
   "DROP FUNCTION IF EXISTS cinema_promote_prepared_branch(text,text), cinema_guard_promotion_seal(), cinema_guard_unopened_assets(), cinema_guard_room_mapping(), cinema_guard_promotion_manifest()",
   "DROP TABLE IF EXISTS cinema_branch_promotions",
   "ALTER TABLE cinema_room_branches DROP CONSTRAINT IF EXISTS cinema_room_mapping_match_fk",
   "ALTER TABLE rooms DROP CONSTRAINT IF EXISTS cinema_rooms_branch_fk",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
