package datastore

import (
 "context"
 "github.com/google/uuid"
 "github.com/uptrace/bun"
)

// Additive migration; legacy chatbot combos are imported as inactive products
// until a manager verifies price and initializes stock.
func CreateConcessionTables(ctx context.Context, db *bun.DB) error {
 return db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx) error {
 for _,q:=range []string{
 "ALTER TABLE bookings ADD COLUMN IF NOT EXISTS concession_amount numeric(10,2) NOT NULL DEFAULT 0",
 "CREATE TABLE IF NOT EXISTS concession_products (id text PRIMARY KEY, name text NOT NULL, category text NOT NULL CHECK(category IN ('POPCORN','DRINK','COMBO','SNACK')), description text NOT NULL DEFAULT '', image_url text NOT NULL DEFAULT '', price bigint NOT NULL CHECK(price>0 AND price<=10000000), stock int NOT NULL DEFAULT 0 CHECK(stock>=0), active boolean NOT NULL DEFAULT false, legacy_catalog_id text UNIQUE, updated_at timestamptz NOT NULL DEFAULT now())",
 "CREATE TABLE IF NOT EXISTS concession_orders (booking_id text PRIMARY KEY REFERENCES bookings(id), pickup_code text NOT NULL UNIQUE, status text NOT NULL CHECK(status IN ('RESERVED','PAID','PREPARING','READY','COLLECTED','CANCELLED')), total bigint NOT NULL CHECK(total>=0), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now())",
 "CREATE TABLE IF NOT EXISTS concession_order_items (booking_id text NOT NULL REFERENCES concession_orders(booking_id) ON DELETE CASCADE, product_id text NOT NULL REFERENCES concession_products(id), name text NOT NULL, unit_price bigint NOT NULL CHECK(unit_price>0), quantity int NOT NULL CHECK(quantity>0), PRIMARY KEY(booking_id,product_id))",
 "CREATE TABLE IF NOT EXISTS concession_stock_log (id bigserial PRIMARY KEY, product_id text NOT NULL REFERENCES concession_products(id), delta int NOT NULL, reason text NOT NULL, booking_id text, actor_id text, created_at timestamptz NOT NULL DEFAULT now())",
 "CREATE INDEX IF NOT EXISTS concession_orders_status_idx ON concession_orders(status)",
 "CREATE TABLE IF NOT EXISTS concession_print_logs (id bigserial PRIMARY KEY, booking_id text NOT NULL REFERENCES bookings(id), ticket_ids jsonb NOT NULL DEFAULT '[]'::jsonb, print_type text NOT NULL CHECK(print_type IN ('MOVIE','CONCESSION','ALL')), actor_id text NOT NULL, created_at timestamptz NOT NULL DEFAULT now())",
 "CREATE INDEX IF NOT EXISTS concession_print_logs_booking_idx ON concession_print_logs(booking_id,created_at DESC)",
 "INSERT INTO concession_products(id,name,category,description,price,stock,active,legacy_catalog_id) SELECT 'legacy-'||id::text,name,'COMBO',description,round(price)::bigint,0,false,id::text FROM chatbot_catalog_items WHERE item_type='combo' AND price>=1 AND price<=10000000 ON CONFLICT(legacy_catalog_id) DO NOTHING",
 } {if _,err:=tx.ExecContext(ctx,q);err!=nil{return err}}
 return nil
 })
}

func DropConcessionTables(ctx context.Context, db *bun.DB) error {
 _,err:=db.ExecContext(ctx,"DROP TABLE IF EXISTS concession_print_logs, concession_stock_log, concession_order_items, concession_orders, concession_products")
 return err
}

func SeedConcessionPermissions(ctx context.Context, db *bun.DB) error {
 var managed bool
 if err:=db.NewRaw("SELECT to_regclass('cinema_access_rules') IS NOT NULL").Scan(ctx,&managed);err!=nil{return err}
 if managed{return nil}

 for _,p:=range []struct{code,name,desc string}{
 {"concession_manage","Quản lý bỏng nước","Quản lý sản phẩm, combo và tồn kho"},
 {"concession_fulfill","Giao bỏng nước","Chuẩn bị và xác nhận giao đồ ăn"},
 }{
 if _,err:=db.ExecContext(ctx,"INSERT INTO permissions(id,name,code,description) VALUES(?,?,?,?) ON CONFLICT(code) DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description",uuid.NewString(),p.name,p.code,p.desc);err!=nil{return err}
 if _,err:=db.ExecContext(ctx,"INSERT INTO role_permissions(id,role_id,permission_id) SELECT ?,r.id,p.id FROM roles r CROSS JOIN permissions p WHERE r.name='admin' AND p.code=? AND NOT EXISTS(SELECT 1 FROM role_permissions rp WHERE rp.role_id=r.id AND rp.permission_id=p.id)",uuid.NewString(),p.code);err!=nil{return err}
 }
 return nil
}
