package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// HQ001 keeps its existing authoritative stock. Other branches use the same
// rows prepared in the workspace, not a copied stock balance.
func CreateCinemaConcessionInventory(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout='10s'`,
   `CREATE OR REPLACE VIEW cinema_concession_inventory AS
     SELECT '00000000-0000-4000-8000-000000000001'::text AS branch_id,p.id,p.name,p.category,p.description,p.image_url,p.price,p.stock,p.active,0::bigint AS revision
     FROM concession_products p
     UNION ALL
     SELECT i.branch_id,p.id,p.name,p.category,p.description,p.image_url,i.price,i.stock,i.enabled AS active,i.revision
     FROM cinema_setup_inventory i JOIN concession_products p ON p.id=i.product_id`,
   `ALTER TABLE concession_stock_log ADD COLUMN IF NOT EXISTS branch_id text NOT NULL DEFAULT '00000000-0000-4000-8000-000000000001' REFERENCES cinema_branches(id)`,
   `CREATE INDEX IF NOT EXISTS concession_stock_log_branch_idx ON concession_stock_log(branch_id,product_id,id DESC)`,
   `CREATE OR REPLACE FUNCTION cinema_guard_concession_log_branch() RETURNS trigger LANGUAGE plpgsql AS $stock_branch$
     BEGIN
      IF NEW.booking_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cinema_booking_branches b WHERE b.booking_id=NEW.booking_id AND b.branch_id=NEW.branch_id)
      THEN RAISE EXCEPTION 'Concession stock log branch does not match booking' USING ERRCODE='23514'; END IF;
      RETURN NEW;
     END; $stock_branch$`,
   `DROP TRIGGER IF EXISTS cinema_guard_concession_log_branch_trigger ON concession_stock_log`,
   `CREATE TRIGGER cinema_guard_concession_log_branch_trigger BEFORE INSERT OR UPDATE OF booking_id,branch_id ON concession_stock_log FOR EACH ROW EXECUTE FUNCTION cinema_guard_concession_log_branch()`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaConcessionInventory(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   "DROP TRIGGER IF EXISTS cinema_guard_concession_log_branch_trigger ON concession_stock_log",
   "DROP FUNCTION IF EXISTS cinema_guard_concession_log_branch()",
   "DROP VIEW IF EXISTS cinema_concession_inventory",
   "ALTER TABLE concession_stock_log DROP COLUMN IF EXISTS branch_id",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
