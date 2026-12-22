-- Development database only. All fixtures and activation roll back.
BEGIN;
DO $smoke$
DECLARE
 bid text:=gen_random_uuid()::text; rid text:=gen_random_uuid()::text; sid text:=gen_random_uuid()::text;
 tid text:=gen_random_uuid()::text; fresh text:=gen_random_uuid()::text;
 uid text; seller text; fulfiller text; mid text; dur int; pid text;
 start_at timestamptz:=date_trunc('minute',clock_timestamp())+interval '1 day';
BEGIN
 SELECT u.id INTO STRICT uid FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name='admin' AND upper(u.status)='ACTIVE' LIMIT 1;
 SELECT u.id INTO STRICT seller FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name IN ('ticket_staff','manager_staff') AND upper(u.status)='ACTIVE'
 AND EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='pos_sell')
 AND EXISTS(SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=r.id AND p.code='payment_process') LIMIT 1;
 SELECT u.id INTO STRICT fulfiller FROM users u JOIN roles r ON r.id=u.role_id JOIN role_permissions rp ON rp.role_id=r.id JOIN permissions p ON p.id=rp.permission_id WHERE r.name IN ('ticket_staff','manager_staff') AND upper(u.status)='ACTIVE' AND p.code='concession_fulfill' LIMIT 1;
 SELECT id,duration INTO STRICT mid,dur FROM movies WHERE status IN ('SHOWING','UPCOMING') AND duration BETWEEN 1 AND 600 LIMIT 1;
 SELECT id INTO STRICT pid FROM concession_products LIMIT 1;
 INSERT INTO cinema_branches(id,code,name,status) VALUES(bid,'T8D_'||upper(left(bid,8)),'Activation smoke','DRAFT');
 BEGIN
  UPDATE cinema_branches SET status='ACTIVE' WHERE id=bid;
  RAISE EXCEPTION 'Direct activation unexpectedly succeeded';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS direct status bypass blocked'; END;
 IF cardinality(cinema_activation_blockers(bid))=0 THEN RAISE EXCEPTION 'Empty workspace marked ready'; END IF;
 INSERT INTO cinema_setup_rooms(id,branch_id,room_number,room_type,capacity) VALUES(rid,bid,1,'STANDARD',1);
 INSERT INTO cinema_setup_seats(id,branch_id,room_id,row_number,seat_number,seat_type,status) VALUES(sid,bid,rid,'A','1','REGULAR','AVAILABLE');
 INSERT INTO cinema_setup_showtimes(id,branch_id,room_id,movie_id,start_time,end_time,format,base_price) VALUES(tid,bid,rid,mid,start_at,start_at+dur*interval '1 minute','2D',60000);
 INSERT INTO cinema_branch_preparations(branch_id,prepared_by) VALUES(bid,uid);
 PERFORM cinema_promote_prepared_branch(bid,uid);
 BEGIN
  PERFORM cinema_activate_branch(bid,uid);
  RAISE EXCEPTION 'Activation without staff or inventory succeeded';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS missing operational prerequisites blocked'; END;
 UPDATE showtimes SET status='CANCELED',updated_at=now() WHERE id=tid;
 INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES(fresh,rid,mid,start_at,start_at+dur*interval '1 minute','2D',60000,'PREPARED');
 -- Use the fixture cinema temporarily. ROLLBACK restores original sites.
 DELETE FROM staff_branch_assignments WHERE user_id IN(seller,fulfiller);
 INSERT INTO staff_branch_assignments(user_id,branch_id) SELECT DISTINCT id,bid FROM unnest(ARRAY[seller,fulfiller]) id;
 INSERT INTO cinema_setup_inventory(branch_id,product_id,price,stock,enabled) VALUES(bid,pid,25000,10,true);
 IF cardinality(cinema_activation_blockers(bid))<>0 THEN RAISE EXCEPTION 'Expected ready: %',cinema_activation_blockers(bid); END IF;
 IF (SELECT status FROM cinema_branches WHERE id=bid)<>'DRAFT' THEN RAISE EXCEPTION 'Unexpected auto activation'; END IF;
 PERFORM cinema_activate_branch(bid,uid);
 PERFORM cinema_activate_branch(bid,uid);
 IF (SELECT status FROM cinema_branches WHERE id=bid)<>'ACTIVE' OR (SELECT status FROM rooms WHERE id=rid)<>'ACTIVE' OR (SELECT status FROM showtimes WHERE id=fresh)<>'SCHEDULED' OR (SELECT status FROM showtimes WHERE id=tid)<>'CANCELED' OR (SELECT count(*) FROM cinema_branch_activations WHERE branch_id=bid)<>1 THEN RAISE EXCEPTION 'Activation state mismatch'; END IF;
 RAISE NOTICE 'PASS promotion recovery, readiness, atomic activation and idempotency';
END; $smoke$;
ROLLBACK;
