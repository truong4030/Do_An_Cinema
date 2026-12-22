package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// A preparation is an explicit, reversible seal of the branch workspace.
// No setup ID is copied into the live booking tables in this phase.
func CreateCinemaSchedulePreparation(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout='10s'`,
   `CREATE TABLE IF NOT EXISTS cinema_branch_preparations (
    branch_id text PRIMARY KEY REFERENCES cinema_branches(id),
    prepared_by text NOT NULL, prepared_at timestamptz NOT NULL DEFAULT now(),
    CHECK(branch_id<>'00000000-0000-4000-8000-000000000001'))`,
   `CREATE OR REPLACE FUNCTION cinema_guard_prepared_workspace() RETURNS trigger LANGUAGE plpgsql AS $prepared$
    DECLARE bid text;
    BEGIN
     IF TG_OP='DELETE' THEN bid:=OLD.branch_id; ELSE bid:=NEW.branch_id; END IF;
     IF TG_OP='UPDATE' THEN
      IF NEW.branch_id IS DISTINCT FROM OLD.branch_id THEN
       RAISE EXCEPTION 'Cannot move a workspace row between branches' USING ERRCODE='23514';
      END IF;
     END IF;
     PERFORM 1 FROM cinema_branches WHERE id=bid FOR UPDATE;
     IF EXISTS(SELECT 1 FROM cinema_branch_preparations WHERE branch_id=bid) THEN
      RAISE EXCEPTION 'Prepared workspace is sealed; reopen before editing' USING ERRCODE='23514';
     END IF;
     IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW;
    END; $prepared$`,
   `CREATE OR REPLACE VIEW cinema_branch_rooms AS
    SELECT m.branch_id,r.id,r.room_number,r.room_type,r.capacity,r.status,CASE WHEN m.branch_id='00000000-0000-4000-8000-000000000001' THEN 'LIVE'::text ELSE 'PROMOTED'::text END AS source
    FROM rooms r JOIN cinema_room_branches m ON m.room_id=r.id
    UNION ALL
    SELECT r.branch_id,r.id,r.room_number,r.room_type,r.capacity,'INACTIVE','PREPARED'
    FROM cinema_setup_rooms r JOIN cinema_branch_preparations p ON p.branch_id=r.branch_id
    WHERE NOT EXISTS(SELECT 1 FROM rooms l WHERE l.id=r.id)`,
   `CREATE OR REPLACE VIEW cinema_branch_seats AS
    SELECT m.branch_id,s.id,s.room_id,s.row_number,s.seat_number,s.seat_type,s.status,CASE WHEN m.branch_id='00000000-0000-4000-8000-000000000001' THEN 'LIVE'::text ELSE 'PROMOTED'::text END AS source
    FROM seats s JOIN cinema_room_branches m ON m.room_id=s.room_id
    UNION ALL
    SELECT s.branch_id,s.id,s.room_id,s.row_number,s.seat_number,s.seat_type,s.status,'PREPARED'
    FROM cinema_setup_seats s JOIN cinema_branch_preparations p ON p.branch_id=s.branch_id
    WHERE NOT EXISTS(SELECT 1 FROM seats l WHERE l.id=s.id)`,
   `CREATE OR REPLACE VIEW cinema_branch_showtimes AS
    SELECT m.branch_id,st.id,st.room_id,st.movie_id,st.start_time,st.end_time,st.format,
     st.base_price,st.status,CASE WHEN m.branch_id='00000000-0000-4000-8000-000000000001' THEN 'LIVE'::text ELSE 'PROMOTED'::text END AS source
    FROM showtimes st JOIN cinema_room_branches m ON m.room_id=st.room_id
    UNION ALL
    SELECT st.branch_id,st.id,st.room_id,st.movie_id,st.start_time,st.end_time,st.format,
     st.base_price::numeric,'PREPARED','PREPARED'
    FROM cinema_setup_showtimes st JOIN cinema_branch_preparations p ON p.branch_id=st.branch_id
    WHERE NOT EXISTS(SELECT 1 FROM showtimes l WHERE l.id=st.id)`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  // Names are compile-time constants, not request data.
  for _,table:=range []string{"cinema_setup_rooms","cinema_setup_seats","cinema_setup_showtimes","cinema_room_plans"}{
   if _,err:=tx.ExecContext(ctx,"DROP TRIGGER IF EXISTS cinema_guard_prepared_workspace_trigger ON "+table);err!=nil{return err}
   if _,err:=tx.ExecContext(ctx,"CREATE TRIGGER cinema_guard_prepared_workspace_trigger BEFORE INSERT OR UPDATE OR DELETE ON "+table+" FOR EACH ROW EXECUTE FUNCTION cinema_guard_prepared_workspace()");err!=nil{return err}
  }
  return nil
 })
}

func DropCinemaSchedulePreparation(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,table:=range []string{"cinema_setup_rooms","cinema_setup_seats","cinema_setup_showtimes","cinema_room_plans"}{
   if _,err:=tx.ExecContext(ctx,"DROP TRIGGER IF EXISTS cinema_guard_prepared_workspace_trigger ON "+table);err!=nil{return err}
  }
  for _,q:=range []string{
   "DROP VIEW IF EXISTS cinema_branch_showtimes,cinema_branch_seats,cinema_branch_rooms",
   "DROP FUNCTION IF EXISTS cinema_guard_prepared_workspace()",
   "DROP TABLE IF EXISTS cinema_branch_preparations",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
