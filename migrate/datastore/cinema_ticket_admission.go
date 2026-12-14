package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// Additive audit migration. Historical identifiers are deliberately retained
// without cascading foreign keys. No old USED ticket is fabricated as a scan.
func CreateCinemaTicketAdmission(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `SET LOCAL lock_timeout='10s'`,
   `CREATE TABLE IF NOT EXISTS cinema_ticket_admission_logs(
    id bigserial PRIMARY KEY,
    branch_id text NOT NULL,
    actor_id text NOT NULL,
    ticket_id text,
    source text NOT NULL CHECK(source IN ('MANUAL','QR_CAMERA','SCANNER')),
    outcome text NOT NULL CHECK(outcome IN ('ACCEPTED','NOT_FOUND','ALREADY_USED','UNPAID','SHOWTIME_CLOSED','TOO_EARLY','TOO_LATE','INVALID_TICKET')),
    checked_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK(outcome<>'ACCEPTED' OR ticket_id IS NOT NULL)
   )`,
   `CREATE UNIQUE INDEX IF NOT EXISTS cinema_admission_ticket_once ON cinema_ticket_admission_logs(ticket_id) WHERE outcome='ACCEPTED'`,
   `CREATE INDEX IF NOT EXISTS cinema_admission_branch_time_idx ON cinema_ticket_admission_logs(branch_id,checked_at DESC,id DESC)`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaTicketAdmission(ctx context.Context,db *bun.DB)error{
 _,err:=db.ExecContext(ctx,"DROP TABLE IF EXISTS cinema_ticket_admission_logs");return err
}
