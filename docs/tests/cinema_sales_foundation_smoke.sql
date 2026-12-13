-- Only on development/test database. Test writes roll back.
BEGIN;
DO $sales_test$
DECLARE
 fixture record;
 wrong_seat text;
 correct_seat text;
 test_booking text := '00000000-0000-4000-8000-000000009998';
BEGIN
 IF EXISTS(SELECT 1 FROM bookings b LEFT JOIN cinema_booking_branches m ON m.booking_id=b.id WHERE m.booking_id IS NULL)
 THEN RAISE EXCEPTION 'Missing booking attribution'; END IF;
 IF EXISTS(SELECT 1 FROM cinema_booking_branches WHERE branch_id<>'00000000-0000-4000-8000-000000000001')
 THEN RAISE EXCEPTION 'Non-legacy booking while sales gate is closed'; END IF;
 SELECT b.user_id,b.showtime_id,st.room_id INTO fixture FROM bookings b JOIN showtimes st ON st.id=b.showtime_id LIMIT 1;
 IF NOT FOUND THEN RAISE NOTICE 'No existing booking fixture, insert checks skipped'; RETURN; END IF;
 SELECT id INTO wrong_seat FROM seats WHERE room_id<>fixture.room_id LIMIT 1;
 SELECT id INTO correct_seat FROM seats WHERE room_id=fixture.room_id LIMIT 1;
 INSERT INTO bookings(id,user_id,showtime_id,total_amount,booking_type,status,created_at)
 VALUES(test_booking,fixture.user_id,fixture.showtime_id,65000,'ONLINE','PENDING',now());
 IF NOT EXISTS(SELECT 1 FROM cinema_booking_branches WHERE booking_id=test_booking AND branch_id='00000000-0000-4000-8000-000000000001')
 THEN RAISE EXCEPTION 'Booking snapshot trigger failed'; END IF;
 IF wrong_seat IS NOT NULL THEN
  BEGIN
   INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(test_booking,wrong_seat,'TEST',65000);
   RAISE EXCEPTION 'Cross-room seat was accepted';
  EXCEPTION WHEN check_violation THEN NULL;
  END;
 ELSE RAISE NOTICE 'No seat from another room, negative test skipped'; END IF;
 IF correct_seat IS NOT NULL THEN
  INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(test_booking,correct_seat,'TEST',65000);
 ELSE RAISE NOTICE 'No seat in fixture room, positive seat test skipped'; END IF;
END;
$sales_test$;
ROLLBACK;
