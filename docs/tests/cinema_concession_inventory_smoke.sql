-- Run on a development DB after migration. All fixture data is rolled back.
BEGIN;
DO $phase5$
DECLARE
 hq1 constant text := '00000000-0000-4000-8000-000000000001';
 hq2 constant text := '00000000-0000-4000-8000-000000000002';
 hq3 constant text := '00000000-0000-4000-8000-000000000003';
 p text := 'phase5-smoke-'||txid_current()::text;
 b text;
 n int;
BEGIN
 INSERT INTO concession_products(id,name,category,price,stock,active)
 VALUES(p,'Phase 5 smoke fixture','DRINK',25000,40,true);
 INSERT INTO cinema_setup_inventory(branch_id,product_id,price,stock,enabled)
 VALUES(hq2,p,27000,5,true),(hq3,p,30000,9,true);
 IF (SELECT count(*) FROM cinema_concession_inventory WHERE id=p)<>3
 THEN RAISE EXCEPTION 'Incorrect stock view'; END IF;
 UPDATE cinema_setup_inventory SET stock=stock-3,revision=revision+1
 WHERE branch_id=hq2 AND product_id=p AND stock>=3;
 UPDATE cinema_setup_inventory SET stock=stock-3,revision=revision+1
 WHERE branch_id=hq2 AND product_id=p AND stock>=3;
 GET DIAGNOSTICS n=ROW_COUNT;
 IF n<>0 THEN RAISE EXCEPTION 'Oversell allowed'; END IF;
 IF (SELECT stock FROM cinema_concession_inventory WHERE id=p AND branch_id=hq1)<>40
 OR (SELECT stock FROM cinema_concession_inventory WHERE id=p AND branch_id=hq2)<>2
 OR (SELECT stock FROM cinema_concession_inventory WHERE id=p AND branch_id=hq3)<>9
 THEN RAISE EXCEPTION 'Branch inventory leaked'; END IF;
 UPDATE cinema_setup_inventory SET stock=stock+3,revision=revision+1
 WHERE branch_id=hq2 AND product_id=p;
 IF (SELECT stock FROM cinema_concession_inventory WHERE id=p AND branch_id=hq2)<>5
 THEN RAISE EXCEPTION 'Release did not restore stock'; END IF;
 INSERT INTO concession_stock_log(branch_id,product_id,delta,reason) VALUES(hq2,p,3,'TEST_RELEASE');
 SELECT booking_id INTO b FROM cinema_booking_branches WHERE branch_id=hq1 LIMIT 1;
 IF b IS NOT NULL THEN
  BEGIN
   INSERT INTO concession_stock_log(branch_id,product_id,delta,reason,booking_id)
   VALUES(hq2,p,-1,'TEST_WRONG_BRANCH',b);
   RAISE EXCEPTION 'Wrong booking branch accepted';
  EXCEPTION WHEN check_violation THEN
   RAISE NOTICE 'PASS: wrong booking branch rejected';
  END;
  INSERT INTO concession_stock_log(branch_id,product_id,delta,reason,booking_id)
  VALUES(hq1,p,-1,'TEST_CORRECT_BRANCH',b);
 ELSE
  RAISE NOTICE 'SKIP: no HQ001 booking for audit guard';
 END IF;
 IF EXISTS(SELECT 1 FROM cinema_branches WHERE id<>hq1 AND status='ACTIVE')
 THEN RAISE EXCEPTION 'Draft branch unexpectedly activated'; END IF;
 RAISE NOTICE 'PASS: inventory view, isolation, oversell guard, release, branch activation gate';
END; $phase5$;
ROLLBACK;
