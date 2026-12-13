package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// Phase 1 is intentionally additive. New branches cannot open sales until
// booking, voucher, inventory, payment and staff scopes have been migrated.
func CreateCinemaBranchTables(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  // Bootstrap assignments only when the assignment table is first created.
  // Existing installations keep their explicit assignments and revocations.
  var existed bool
  if err:=tx.NewRaw("SELECT to_regclass('public.staff_branch_assignments') IS NOT NULL").Scan(ctx,&existed);err!=nil{return err}
  for _,q:=range []string{
   `CREATE TABLE IF NOT EXISTS cinema_branches (
     id text PRIMARY KEY, code text NOT NULL UNIQUE CHECK(code ~ '^[A-Z0-9_-]{3,20}$'),
     name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 150), city text NOT NULL DEFAULT '',
     address text NOT NULL DEFAULT '', phone text NOT NULL DEFAULT '',
     image_url text NOT NULL DEFAULT '', status text NOT NULL DEFAULT 'DRAFT',
     created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
     CONSTRAINT cinema_phase_one_gate CHECK((id='00000000-0000-4000-8000-000000000001' AND code='HQ001' AND status='ACTIVE') OR (id<>'00000000-0000-4000-8000-000000000001' AND code<>'HQ001' AND status='DRAFT')))`,
   `INSERT INTO cinema_branches(id,code,name,city,status) VALUES
    ('00000000-0000-4000-8000-000000000001','HQ001','HQ Cinema – Chi nhánh hiện tại','','ACTIVE'),
    ('00000000-0000-4000-8000-000000000002','HQ002','HQ Cinema Cầu Giấy','Hà Nội','DRAFT'),
    ('00000000-0000-4000-8000-000000000003','HQ003','HQ Cinema Hà Đông','Hà Nội','DRAFT'),
    ('00000000-0000-4000-8000-000000000004','HQ004','HQ Cinema Long Biên','Hà Nội','DRAFT')
    ON CONFLICT(id) DO NOTHING`,
   // Keep legacy room schema untouched: several existing services scan rooms.*.
   `CREATE TABLE IF NOT EXISTS cinema_room_branches (
     room_id text PRIMARY KEY REFERENCES rooms(id) ON DELETE CASCADE,
     branch_id text NOT NULL REFERENCES cinema_branches(id),
     CONSTRAINT cinema_room_phase_one_gate CHECK(branch_id='00000000-0000-4000-8000-000000000001'))`,
   `INSERT INTO cinema_room_branches(room_id,branch_id)
    SELECT r.id,coalesce(to_jsonb(r)->>'branch_id','00000000-0000-4000-8000-000000000001') FROM rooms r ON CONFLICT(room_id) DO NOTHING`,
   `CREATE OR REPLACE FUNCTION cinema_assign_legacy_room() RETURNS trigger LANGUAGE plpgsql AS $cinema_room$
    BEGIN INSERT INTO cinema_room_branches(room_id,branch_id) VALUES(NEW.id,coalesce(to_jsonb(NEW)->>'branch_id','00000000-0000-4000-8000-000000000001'))
    ON CONFLICT(room_id) DO NOTHING; RETURN NEW; END; $cinema_room$`,
   `DROP TRIGGER IF EXISTS cinema_assign_legacy_room_trigger ON rooms`,
   `CREATE TRIGGER cinema_assign_legacy_room_trigger AFTER INSERT ON rooms FOR EACH ROW EXECUTE FUNCTION cinema_assign_legacy_room()`,
   `CREATE TABLE IF NOT EXISTS staff_branch_assignments (
    user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    branch_id text NOT NULL REFERENCES cinema_branches(id),
    assigned_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,branch_id))`,
   `CREATE INDEX IF NOT EXISTS staff_branch_assignments_branch_idx ON staff_branch_assignments(branch_id,user_id)`,
   // Planning only: no connection to real room, seat or showtime tables.
   `CREATE TABLE IF NOT EXISTS cinema_room_plans (
    branch_id text NOT NULL REFERENCES cinema_branches(id),
    room_number int NOT NULL CHECK(room_number>0 AND room_number<=9999),
    room_type text NOT NULL CHECK(room_type IN ('STANDARD','VIP','IMAX')),
    capacity int NOT NULL CHECK(capacity BETWEEN 1 AND 500),
    PRIMARY KEY(branch_id,room_number),
    CHECK(branch_id<>'00000000-0000-4000-8000-000000000001'))`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  if !existed{
   if _,err:=tx.ExecContext(ctx,`INSERT INTO staff_branch_assignments(user_id,branch_id)
   SELECT u.id,'00000000-0000-4000-8000-000000000001' FROM users u JOIN roles r ON r.id=u.role_id
   WHERE r.name IN ('manager_staff','ticket_staff') ON CONFLICT DO NOTHING`);err!=nil{return err}
  }
  return nil
 })
}

// Only used after a fresh database seed. New staff on existing installations
// must be assigned explicitly by an administrator.
func SeedLegacyBranchAssignments(ctx context.Context,db *bun.DB)error{
 _,err:=db.ExecContext(ctx,`INSERT INTO staff_branch_assignments(user_id,branch_id)
 SELECT u.id,'00000000-0000-4000-8000-000000000001' FROM users u JOIN roles r ON r.id=u.role_id
 WHERE r.name IN ('manager_staff','ticket_staff') ON CONFLICT DO NOTHING`)
 return err
}
func DropCinemaBranchTables(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   "DROP TRIGGER IF EXISTS cinema_assign_legacy_room_trigger ON rooms",
   "DROP FUNCTION IF EXISTS cinema_assign_legacy_room()",
   "DROP TABLE IF EXISTS cinema_room_plans, staff_branch_assignments, cinema_room_branches, cinema_branches",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
