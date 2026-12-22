package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// Empty scope means the existing all-cinema entitlement. New selected
// scopes are written atomically with a voucher and are not editable by API.
func CreateCinemaVoucherScopes(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   "SET LOCAL lock_timeout = '10s'",
   `CREATE TABLE IF NOT EXISTS voucher_branches (
    voucher_id text NOT NULL REFERENCES vouchers(id) ON DELETE CASCADE,
    branch_id text NOT NULL REFERENCES cinema_branches(id),
    PRIMARY KEY(voucher_id,branch_id))`,
   "CREATE INDEX IF NOT EXISTS voucher_branches_branch_idx ON voucher_branches(branch_id,voucher_id)",
   // A second line of defense against bypassing the voucher-service checkout.
   `CREATE OR REPLACE FUNCTION cinema_guard_voucher_scope() RETURNS trigger LANGUAGE plpgsql AS $voucher_scope$
    DECLARE vid text; bid text;
    BEGIN
     SELECT voucher_id INTO STRICT vid FROM user_vouchers WHERE id=NEW.user_voucher_id;
     PERFORM id FROM vouchers WHERE id=vid FOR SHARE;
     SELECT branch_id INTO STRICT bid FROM cinema_booking_branches WHERE booking_id=NEW.booking_id;
     IF EXISTS(SELECT 1 FROM voucher_branches WHERE voucher_id=vid)
        AND NOT EXISTS(SELECT 1 FROM voucher_branches WHERE voucher_id=vid AND branch_id=bid)
     THEN RAISE EXCEPTION 'Voucher is not valid at the booking branch' USING ERRCODE='23514'; END IF;
     RETURN NEW;
    END; $voucher_scope$`,
   "DROP TRIGGER IF EXISTS cinema_guard_voucher_scope_trigger ON voucher_usages",
   "CREATE TRIGGER cinema_guard_voucher_scope_trigger BEFORE INSERT OR UPDATE OF booking_id,user_voucher_id ON voucher_usages FOR EACH ROW EXECUTE FUNCTION cinema_guard_voucher_scope()",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaVoucherScopes(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   "DROP TRIGGER IF EXISTS cinema_guard_voucher_scope_trigger ON voucher_usages",
   "DROP FUNCTION IF EXISTS cinema_guard_voucher_scope()",
   "DROP TABLE IF EXISTS voucher_branches",
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
