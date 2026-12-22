-- Run only on a disposable migrated development/test database.
-- Writes are rolled back; no real claim or booking changes.
BEGIN;
DO $voucher_test$
DECLARE
 fixture record;
 vid text := '00000000-0000-4000-8000-000000009921';
 uid text := '00000000-0000-4000-8000-000000009922';
 use_id text := '00000000-0000-4000-8000-000000009923';
 branch_a text := '00000000-0000-4000-8000-000000000001';
 branch_b text := '00000000-0000-4000-8000-000000000002';
BEGIN
 SELECT b.id,b.user_id INTO fixture FROM bookings b JOIN cinema_booking_branches cb ON cb.booking_id=b.id WHERE cb.branch_id=branch_a LIMIT 1;
 IF NOT FOUND THEN RAISE EXCEPTION 'Test database needs an HQ001 booking fixture'; END IF;
 INSERT INTO vouchers(id,code,name,discount_type,discount_value,total_quantity,start_at,end_at,status,created_by)
 VALUES(vid,'TEST_SCOPE_9921','Rollback voucher test','FIXED',1000,10,now()-interval '1 hour',now()+interval '1 hour','DRAFT',fixture.user_id);
 INSERT INTO user_vouchers(id,user_id,voucher_id) VALUES(uid,fixture.user_id,vid);
 INSERT INTO voucher_branches(voucher_id,branch_id) VALUES(vid,branch_b);
 BEGIN
  INSERT INTO voucher_usages(id,user_voucher_id,booking_id,original_amount,discount_amount,final_amount,status,expires_at)
  VALUES(use_id,uid,fixture.id,65000,1000,64000,'RELEASED',now());
  RAISE EXCEPTION 'Wrong-branch voucher usage accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
 -- Direct test fixture manipulation only, not an application feature.
 INSERT INTO voucher_branches(voucher_id,branch_id) VALUES(vid,branch_a);
 INSERT INTO voucher_usages(id,user_voucher_id,booking_id,original_amount,discount_amount,final_amount,status,expires_at)
 VALUES(use_id,uid,fixture.id,65000,1000,64000,'RELEASED',now());
 DELETE FROM voucher_usages WHERE id=use_id;
 DELETE FROM voucher_branches WHERE voucher_id=vid;
 INSERT INTO voucher_usages(id,user_voucher_id,booking_id,original_amount,discount_amount,final_amount,status,expires_at)
 VALUES(use_id,uid,fixture.id,65000,1000,64000,'RELEASED',now());
 RAISE NOTICE 'Wrong-branch denied, matching and global scopes accepted';
END;
$voucher_test$;
ROLLBACK;
