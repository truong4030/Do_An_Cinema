-- Development database only. No real money, provider callback or persistent fixture.
BEGIN;
DO $phase7$
DECLARE
 legacy text := '00000000-0000-4000-8000-000000000001';
 prefix text := 'phase7-smoke-'||txid_current()::text;
 rid text := prefix||'-room';
 sid1 text := prefix||'-seat1'; sid2 text := prefix||'-seat2'; sid3 text := prefix||'-seat3';
 stid text := prefix||'-showtime'; next_st text := prefix||'-next';
 b1 text := prefix||'-booking1'; b2 text := prefix||'-booking2'; b3 text := prefix||'-booking3'; b4 text := prefix||'-booking4';
 p1 text := prefix||'-payment1'; p2 text := prefix||'-payment2';
 mid text; uid text; draft_st text; rn int;
 got_branch text; issued int; before_count bigint; active_before text[];
 fixture_branch text:=gen_random_uuid()::text; fixture_room text:=gen_random_uuid()::text;
 fixture_actor text; fixture_movie text; fixture_duration int;
 fixture_start timestamptz:=date_trunc('minute',clock_timestamp())+interval '1 day';
BEGIN
 SELECT id INTO uid FROM users WHERE upper(status)='ACTIVE' LIMIT 1;
 SELECT id INTO mid FROM movies WHERE status='SHOWING' LIMIT 1;
 SELECT coalesce(max(room_number),0)+1 INTO rn FROM rooms WHERE branch_id=legacy;
 IF uid IS NULL OR mid IS NULL THEN RAISE EXCEPTION 'Seeded active user and showing movie required'; END IF;
 SELECT ARRAY(SELECT id FROM cinema_branches WHERE status='ACTIVE' ORDER BY id) INTO active_before;
 SELECT count(*) INTO before_count FROM cinema_branch_payments;
 INSERT INTO rooms(id,room_number,room_type,capacity,status) VALUES(rid,rn,'STANDARD',3,'ACTIVE');
 INSERT INTO seats(id,room_id,row_number,seat_number,seat_type,status) VALUES
 (sid1,rid,'A','1','REGULAR','AVAILABLE'),(sid2,rid,'A','2','VIP','AVAILABLE'),(sid3,rid,'A','3','REGULAR','AVAILABLE');
 INSERT INTO showtimes(id,room_id,movie_id,start_time,end_time,format,base_price,status) VALUES
 (stid,rid,mid,now()+interval '1 day',now()+interval '1 day 2 hours','2D',60000,'SCHEDULED'),
 (next_st,rid,mid,now()+interval '1 day 3 hours',now()+interval '1 day 5 hours','2D',60000,'SCHEDULED');
 INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type)
 VALUES(b1,uid,stid,60000,60000,'CONFIRMED','PENDING','ONLINE'),
 (b2,uid,stid,60000,60000,'CONFIRMED','PENDING','ONLINE'),
 (b3,uid,next_st,60000,60000,'CONFIRMED','PENDING','OFFLINE'),
 (b4,uid,stid,90000,90000,'CONFIRMED','PENDING','OFFLINE');
 INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(b1,sid1,'A1',60000);
 BEGIN
  INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(b2,sid1,'A1',60000);
  RAISE EXCEPTION 'Duplicate pending seat claim accepted';
 EXCEPTION WHEN unique_violation THEN RAISE NOTICE 'PASS: duplicate pending claim rejected without Redis';
 END;
 INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(b3,sid1,'A1',60000);
 RAISE NOTICE 'PASS: same physical seat is allowed for another showtime';
 BEGIN
  UPDATE bookings SET status='CONFIRMED' WHERE id=b1;
  RAISE EXCEPTION 'Unpaid booking confirmed';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: unpaid confirmation blocked';
 END;
 BEGIN
  INSERT INTO tickets(id,booking_id,showtime_id,seat_id,status) VALUES(prefix||'-unpaid-ticket',b1,stid,sid1,'UNUSED');
  RAISE EXCEPTION 'Unpaid ticket issued';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: unpaid ticket blocked';
 END;
 BEGIN
  INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status)
  VALUES(p1,b1,1,now(),'','PENDING');
  RAISE EXCEPTION 'Wrong amount accepted';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: wrong payment amount rejected';
 END;
 SELECT cinema_assert_payable(b1) INTO got_branch;
 IF got_branch<>legacy THEN RAISE EXCEPTION 'Incorrect booking branch'; END IF;
 INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status)
 VALUES(p1,b1,60000,now(),'','PENDING');
 BEGIN
  INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status)
  VALUES(prefix||'-duplicate-payment',b1,60000,now(),'','PENDING');
  RAISE EXCEPTION 'Duplicate payment accepted';
 EXCEPTION WHEN unique_violation THEN RAISE NOTICE 'PASS: one payment per booking';
 END;
 BEGIN
  UPDATE bookings SET total_amount=1 WHERE id=b1;
  RAISE EXCEPTION 'Checkout price changed after payment creation';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: checkout total immutable after payment creation';
 END;
 UPDATE payments SET status='COMPLETED',payment_method='BANK_TRANSFER',transaction_id=prefix||'-reference' WHERE id=p1;
 SELECT cinema_finalize_paid_booking(b1) INTO issued;
 IF issued<>1 THEN RAISE EXCEPTION 'Expected one newly issued ticket'; END IF;
 SELECT cinema_finalize_paid_booking(b1) INTO issued;
 IF issued<>0 OR (SELECT count(*) FROM tickets WHERE booking_id=b1)<>1
 OR NOT EXISTS(SELECT 1 FROM cinema_branch_payments WHERE payment_id=p1 AND branch_id=legacy AND status='COMPLETED')
 OR NOT EXISTS(SELECT 1 FROM cinema_branch_tickets WHERE booking_id=b1 AND branch_id=legacy AND seat_id=sid1)
 OR NOT EXISTS(SELECT 1 FROM bookings WHERE id=b1 AND status='CONFIRMED')
 THEN RAISE EXCEPTION 'Paid finalization failed or duplicate ticket'; END IF;
 RAISE NOTICE 'PASS: atomic finalization, original branch and repeat ticket issue';
 BEGIN
  UPDATE bookings SET status='CANCELLED' WHERE id=b1;
  RAISE EXCEPTION 'Paid booking cancelled';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: paid cancellation rejected';
 END;
 BEGIN
  INSERT INTO payments(id,booking_id,amount,payment_date,payment_method,status,transaction_id)
  VALUES(p2,b3,60000,now(),'BANK_TRANSFER','COMPLETED',prefix||'-reference');
  RAISE EXCEPTION 'Duplicate provider reference accepted';
 EXCEPTION WHEN unique_violation THEN RAISE NOTICE 'PASS: provider reference cannot settle two bookings';
 END;
 UPDATE bookings SET status='CANCELLED' WHERE id=b3;
 INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type)
 VALUES(prefix||'-retry-booking',uid,next_st,60000,60000,'CONFIRMED','PENDING','OFFLINE');
 INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(prefix||'-retry-booking',sid1,'A1',60000);
 RAISE NOTICE 'PASS: cancelled unpaid claim can be reserved again';
 INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(b4,sid2,'A2',90000);
 UPDATE bookings SET discount_amount=10000,total_amount=80000,voucher_code='INVALID-FIXTURE' WHERE id=b4;
 BEGIN
  PERFORM cinema_assert_payable(b4);
  RAISE EXCEPTION 'Missing voucher reservation accepted';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: missing voucher reservation rejected';
 END;
 UPDATE bookings SET discount_amount=0,voucher_code=NULL,concession_amount=20000,total_amount=110000 WHERE id=b4;
 BEGIN
  PERFORM cinema_assert_payable(b4);
  RAISE EXCEPTION 'Missing concession reservation accepted';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: missing concession reservation rejected';
 END;
 UPDATE bookings SET concession_amount=0,total_amount=90000,created_at=now()-interval '6 minutes' WHERE id=b4;
 BEGIN
  PERFORM cinema_assert_payable(b4);
  RAISE EXCEPTION 'Expired booking accepted';
 EXCEPTION WHEN check_violation THEN RAISE NOTICE 'PASS: expired booking rejected';
 END;
 SELECT st.id INTO draft_st FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN cinema_branches c ON c.id=r.branch_id WHERE c.status='DRAFT' LIMIT 1;
 IF draft_st IS NULL THEN
  -- An installation may already have activated every prepared cinema.
  SELECT u.id INTO STRICT fixture_actor FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name='admin' AND upper(u.status)='ACTIVE' LIMIT 1;
  SELECT id,duration INTO STRICT fixture_movie,fixture_duration FROM movies WHERE status='SHOWING' AND duration BETWEEN 1 AND 600 LIMIT 1;
  draft_st:=gen_random_uuid()::text;
  INSERT INTO cinema_branches(id,code,name,status) VALUES(fixture_branch,'T7_'||upper(left(fixture_branch,8)),'Payment smoke','DRAFT');
  INSERT INTO cinema_setup_rooms(id,branch_id,room_number,room_type,capacity) VALUES(fixture_room,fixture_branch,1,'STANDARD',1);
  INSERT INTO cinema_setup_seats(id,branch_id,room_id,row_number,seat_number,seat_type,status)
   VALUES(gen_random_uuid()::text,fixture_branch,fixture_room,'A','01','REGULAR','AVAILABLE');
  INSERT INTO cinema_setup_showtimes(id,branch_id,room_id,movie_id,start_time,end_time,format,base_price)
   VALUES(draft_st,fixture_branch,fixture_room,fixture_movie,fixture_start,fixture_start+fixture_duration*interval '1 minute','2D',60000);
  INSERT INTO cinema_branch_preparations(branch_id,prepared_by) VALUES(fixture_branch,fixture_actor);
  PERFORM cinema_promote_prepared_branch(fixture_branch,fixture_actor);
 END IF;
 IF draft_st IS NOT NULL THEN
  BEGIN
   INSERT INTO bookings(id,user_id,showtime_id,original_amount,total_amount,checkout_status,status,booking_type)
   VALUES(prefix||'-draft-booking',uid,draft_st,60000,60000,'CONFIRMED','PENDING','ONLINE');
   RAISE EXCEPTION 'DRAFT booking allowed';
  EXCEPTION WHEN no_data_found OR check_violation THEN RAISE NOTICE 'PASS: promoted DRAFT booking rejected';
  END;
 ELSE RAISE EXCEPTION 'Missing promoted DRAFT fixture'; END IF;
 IF (SELECT count(*) FROM cinema_branch_payments)<>before_count+1 THEN RAISE EXCEPTION 'Unexpected payment record count'; END IF;
 IF ARRAY(SELECT id FROM cinema_branches WHERE status='ACTIVE' ORDER BY id) IS DISTINCT FROM active_before
 THEN RAISE EXCEPTION 'Activation changed during payment'; END IF;
 IF to_regclass('cinema_branch_activations') IS NULL THEN
  IF EXISTS(SELECT 1 FROM cinema_branches WHERE id<>legacy AND status='ACTIVE') THEN RAISE EXCEPTION 'Activation gate breached'; END IF;
 ELSIF EXISTS(SELECT 1 FROM cinema_branches c WHERE c.id<>legacy AND c.status='ACTIVE'
  AND NOT EXISTS(SELECT 1 FROM cinema_branch_activations a WHERE a.branch_id=c.id))
 THEN RAISE EXCEPTION 'Active cinema without activation history'; END IF;
 RAISE NOTICE 'PASS: Phase 7A payment integrity and branch gate';
END; $phase7$;
ROLLBACK;
