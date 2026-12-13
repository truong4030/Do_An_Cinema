package datastore

import (
 "context"
 "github.com/uptrace/bun"
)

// Durable, branch-scoped setup data. These IDs are reserved for a future
// transactional promotion into rooms/seats/showtimes, not exposed to sales.
func CreateCinemaWorkspaceTables(ctx context.Context,db *bun.DB)error{
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  for _,q:=range []string{
   `CREATE TABLE IF NOT EXISTS cinema_setup_rooms (
    id text PRIMARY KEY, branch_id text NOT NULL REFERENCES cinema_branches(id),
    room_number int NOT NULL CHECK(room_number BETWEEN 1 AND 9999),
    room_type text NOT NULL CHECK(room_type IN ('STANDARD','VIP','IMAX')),
    capacity int NOT NULL CHECK(capacity BETWEEN 1 AND 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(branch_id,room_number), UNIQUE(branch_id,id),
    CHECK(branch_id<>'00000000-0000-4000-8000-000000000001'))`,
   `CREATE TABLE IF NOT EXISTS cinema_setup_seats (
    id text PRIMARY KEY, branch_id text NOT NULL, room_id text NOT NULL,
    row_number text NOT NULL, seat_number text NOT NULL,
    seat_type text NOT NULL CHECK(seat_type IN ('REGULAR','VIP','COUPLE')),
    status text NOT NULL DEFAULT 'AVAILABLE' CHECK(status IN ('AVAILABLE','MAINTENANCE','BLOCKED')),
    FOREIGN KEY(branch_id,room_id) REFERENCES cinema_setup_rooms(branch_id,id) ON DELETE CASCADE,
    UNIQUE(room_id,row_number,seat_number))`,
   `CREATE TABLE IF NOT EXISTS cinema_setup_showtimes (
    id text PRIMARY KEY, branch_id text NOT NULL, room_id text NOT NULL,
    movie_id text NOT NULL REFERENCES movies(id),
    start_time timestamptz NOT NULL, end_time timestamptz NOT NULL,
    format text NOT NULL CHECK(format IN ('2D','3D','IMAX')),
    base_price bigint NOT NULL CHECK(base_price BETWEEN 1 AND 10000000),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(branch_id,room_id) REFERENCES cinema_setup_rooms(branch_id,id),
    CHECK(end_time>start_time))`,
   `CREATE INDEX IF NOT EXISTS cinema_setup_showtimes_room_time_idx ON cinema_setup_showtimes(room_id,start_time,end_time)`,
   `CREATE INDEX IF NOT EXISTS cinema_setup_seats_branch_room_idx ON cinema_setup_seats(branch_id,room_id)`,
  }{if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
  return nil
 })
}
func DropCinemaWorkspaceTables(ctx context.Context,db *bun.DB)error{
 _,err:=db.ExecContext(ctx,"DROP TABLE IF EXISTS cinema_setup_showtimes, cinema_setup_seats, cinema_setup_rooms")
 return err
}
