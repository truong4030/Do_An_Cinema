# Phase 8D — Controlled branch activation

This upgrade provides an explicit activation operation for promoted DRAFT cinemas. Deploy and test on the local development environment first. No migration or build activates any real branch. No automatic deactivation, refund, room expansion or deletion of historical assets. Existing rooms and their layouts remain fixed after promotion; seat status, future schedules and branch inventory can be managed. HQ001 retains its existing management APIs, now with explicit HQ001 staff assignment for mutations. The cinema workspace also requires assignment for HQ001 non-admin users.

## Readiness and operation
Admin uses Quản lý chi nhánh -> Không gian chi nhánh -> Kiểm tra và kích hoạt chi nhánh. Readiness uses physical tables, not the original sealed schedule. A promoted DRAFT may cancel obsolete PREPARED schedules and add future PREPARED schedules with a 15-minute turnover gap, compatible movie/format and positive even whole-VND base price. Cancel does not delete history and is allowed only when no bookings or tickets exist. Active branches add SCHEDULED schedules. Seat status changes cannot affect seats with pending/confirmed bookings or tickets in an unfinished showtime. Branch inventory uses the same authoritative stock rows and optimistic revision checks; no transfer from HQ001. Only admins activate, after typing exact branch code. SQL function checks readiness again under branch lock, records activation, switches branch and rooms ACTIVE, converts valid PREPARED showtimes to SCHEDULED, atomically. Direct status update without activation record is rejected. A database administrator with arbitrary SQL access is not a security boundary.

Activation requires completed promotion, complete layout and available seats, future schedules, no invalid PREPARED schedules, no overlap, an active assigned staff member with ticket_issue + payment_process, an active assigned staff member with concession_fulfill (may be same), and enabled stocked products. These are project-specific policies. If an expired PREPARED showtime is a blocker, cancel it and add future schedule. If still unpromoted and preparation is stale, reopen preparation and correct it before promoting. Activation is one-way in this release. The new readiness and activation record are not proof of full real-world acceptance.

Food fulfillment now selects eligible ACTIVE assigned branch using GET /api/v1/admin/concessions/fulfillment/branches. Order list and fulfillment require explicit branch_id; pickup lookup receives branch_id from UI. Paid booking and payment amount must match; the existing status transitions remain PAID -> PREPARING -> READY -> COLLECTED. Active branch inventory is editable in the branch workspace. The old central catalog management page is still HQ001; analytics and chatbot branch isolation remain Phase 9 and 10. Do not use a real production environment until regression and authorization tests are complete.

## Deployment
From working Phase 8C installation, finish test transactions, pull and build:
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build migrate cinema-service movie-service concession-service frontend
```
Stop on build error. Backup database before migration:
```powershell
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/pre_activation.dump
docker compose cp postgres:/tmp/pre_activation.dump ./pre_activation.dump
docker compose stop api-gateway
docker compose run --rm --no-deps migrate branch-activation
```
Do not use reset, down, delete volumes or seed. Only if migration succeeds:
```powershell
docker compose up -d --no-deps --no-build --force-recreate cinema-service movie-service concession-service frontend
docker compose start api-gateway
docker compose restart nginx
docker compose ps -a
```
Booking/payment/worker images unchanged since Phase 8C. No need to rebuild them if previous release deployed. Verify HQ001 still ACTIVE and HQ002/3/4 DRAFT. Run the rollback smoke test (development seeded DB only; requires admin, eligible staff and movie/product fixtures):
```powershell
Get-Content -Raw .\docs\tests\cinema_activation_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
```
If test fails do not activate. The SQL test uses temporary branch fixtures inside a rolled-back transaction. Cinema service runs route authentication unit tests on build. Neither Docker nor PostgreSQL smoke test has been executed by ChatGPT.

## Two-branch acceptance, local development only
Check HQ002 readiness and prepare staff, inventory and future schedules. Do not change status manually. Before clicking activate, verify HQ001 customer, POS, ticket/QR and food fulfillment still work. After rollback test passes, use explicit Admin activation of HQ002. Verify public schedules, branch selectors and counts; HQ003/4 remain DRAFT. Use test transactions only:
- HQ002 online checkout (voucher valid only in HQ002, branch stock reserve, cancel/restore on expiry; no real payment).
- HQ002 offline CASH test, two seats and one food item. Check immutable booking branch, exact payment amount and ticket count.
- Confirm no HQ001 stock decrement on HQ002 sale; print slips with HQ002; fulfill HQ002 only; scan test ticket in proper admission window, reject scan at HQ001.
- Same staff assigned HQ002 only cannot mutate HQ001 rooms/schedules or access HQ001 POS/print/fulfillment; wrong branch test on each. Admin can explicitly choose either. Unassigned staff cannot sell. Check two-account seat contention and payment replay in isolated tests.
- Create new future schedule in HQ002 and check public visibility, no changes to HQ001. Cancel only unbooked schedule. Check historical records still readable.
- Phase 9/10 remain outstanding. Current legacy global reporting/chatbot behavior must not be represented as scoped across cinemas. No production readiness claim.

## Diagnostics
```powershell
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT b.code,b.status,a.activated_at FROM cinema_branches b LEFT JOIN cinema_branch_activations a ON a.branch_id=b.id ORDER BY b.code;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT c.code,r.status,count(*) FROM rooms r JOIN cinema_branches c ON c.id=r.branch_id GROUP BY c.code,r.status ORDER BY c.code,r.status;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT c.code,s.status,count(*) FROM showtimes s JOIN rooms r ON r.id=s.room_id JOIN cinema_branches c ON c.id=r.branch_id GROUP BY c.code,s.status ORDER BY c.code,s.status;"
```
