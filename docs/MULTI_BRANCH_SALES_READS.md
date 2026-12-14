# Phase 7B — Branch-aware public sales reads

## Scope
Builds on the Phase 7A transaction/claim rules. No database schema migration, payment change, seed reset, branch activation, or change to legacy admin write paths. HQ001 remains the only ACTIVE branch under the existing database gate. This phase removes the customer-facing dependence on legacy HQ001-only room/showtime/seat reads; enabling and testing real sales at a second ACTIVE branch is still a future gated operation.

## Public contract
All responses use the existing cinema-service envelope {code,data} and Cache-Control: no-store.

| GET route | Result |
|---|---|
| /api/v1/cinemas/showtimes?branch_id=...&date=YYYY-MM-DD | Paginated future sales schedule, filtered by physical room ownership and ACTIVE branch/room; legacy default unchanged |
| /api/v1/cinemas/showtimes/{id}/booking?branch_id=... | Branch metadata, showtime, movie, room, seats, advisory prices, initial availability |
| /api/v1/cinemas/showtimes/{id}/availability?branch_id=... | Seat IDs for locked (PENDING), booked (CONFIRMED or existing ticket), unavailable (physical status or invalid price), available_count, observed_at |

The showtime ID resolves the actual branch on the server. Optional branch_id is an additional equality constraint, never authority. Invalid UUID gives 400, absent or mismatched ID, inactive/DRAFT branch, inactive room, past/non-SCHEDULED showtime or nonpositive base price gives 404. The new reads use physical tables and exact room mapping, no PREPARED data or LIVE-only view source tag. Detail and availability run in separate read-only repeatable-read transactions. Sold takes precedence over held, held over unavailable. No customer, payment, booking ID or staff data is returned. Pending bookings block seats until cancellation commits even if TTL expires. A transient Redis lock before the booking transaction commits is not displayed by the new endpoint; final booking still rechecks Redis and locks authoritative DB rows.

## Frontend
Movie cards/list route to the shared branch-filtered schedule rather than the old HQ001 modal. The selected branch is preserved in booking links and after login. Booking detail comes from the new endpoint; polling every five seconds continues during seat selection, discards stale responses and removes selected seats that become unavailable. Booking submit rechecks availability and guards duplicate clicks. Polling failure blocks submission; actual Booking Service transaction is the final authority. Existing POS still lists HQ001 through legacy admin APIs but uses the new availability hook, ignores past showtimes and blocks selection while availability cannot be verified. A staff branch selector and branch-scoped POS operations are Phase 8.

The existing VND integer total_amount checkout contract is unchanged. Use whole-VND seat prices (e.g. even whole-VND base price) for this rollout; fractional VND pricing from odd or fractional base price is an existing limitation to resolve before widening price policy. This is not a payment migration.

## Internal RPC
Movie gRPC reads through a separate primary-DB BranchReader, not the legacy cached management repository. GetShowtime/GetShowtimes/GetSeatDetails return actual physical records for ACTIVE branches, including historical showtimes of active branches. Price RPC requires an active future SCHEDULED showtime, active room, exact seat count and matching room. Committed pending/confirmed claims and tickets are considered unavailable. RPC quote is advisory, not a transaction or lock; no protobuf wire format changes. No data from DRAFT branches. Closed-branch historical reporting and internal RPC network authorization are future scope; this phase does not create a branch deactivation operation. Legacy REST admin read/write paths continue to be HQ001-scoped. Existing booking history uses its Phase 7A snapshot-based database read.

## Build / deploy (local dev)
Start from the existing migrated Phase 7A DB, do not run migrations or delete volumes. Stop test transactions first.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build cinema-service movie-service api-gateway frontend
```
Cinema Service Dockerfile already runs go test; Movie Service and API Gateway now run targeted Go tests. If any build fails, stop; do not recreate services.
```powershell
docker compose stop api-gateway
docker compose up -d --no-deps --no-build --force-recreate cinema-service movie-service frontend
docker compose up -d --no-deps --no-build --force-recreate api-gateway
docker compose restart nginx
docker compose ps -a
```
No need to rebuild booking/payment/voucher/concession/worker or migrate.

## API regression (PowerShell)
Choose a real future active showtime. If none exists, create a future HQ001 showtime using the existing admin UI, do not alter historical data.
```powershell
$hq1 = '00000000-0000-4000-8000-000000000001'
$hq2 = '00000000-0000-4000-8000-000000000002'
$st = (docker compose exec -T postgres psql -U postgres -d cinema_app -At -c "SELECT st.id FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN cinema_branches b ON b.id=r.branch_id WHERE b.code='HQ001' AND b.status='ACTIVE' AND r.status='ACTIVE' AND st.status='SCHEDULED' AND st.start_time>now() AND st.base_price>0 ORDER BY st.start_time LIMIT 1;").Trim()
$base = "http://localhost:8000/api/v1/cinemas/showtimes/$st"
$d = (Invoke-RestMethod "$base/booking?branch_id=$hq1").data
$d | Select-Object id,branch_code,branch_name,room_id,base_price
$d.room
$d.seats.Count
(Invoke-RestMethod "$base/availability?branch_id=$hq1").data | ConvertTo-Json -Depth 4
curl.exe -i "$base/booking?branch_id=$hq2"
curl.exe -i "$base/availability?branch_id=$hq2"
curl.exe -i "http://localhost:8000/api/v1/cinemas/showtimes/bad/booking"
curl.exe -i "http://localhost:8000/api/v1/cinemas/showtimes?branch_id=$hq2"
```
Expected HQ001 detail/availability 200, matching room/branch, capacity and seat count (if layout complete), disjoint availability arrays, 404 wrong branch and draft schedule, 400 malformed ID.
```powershell
$draft = (docker compose exec -T postgres psql -U postgres -d cinema_app -At -c "SELECT st.id FROM showtimes st JOIN rooms r ON r.id=st.room_id JOIN cinema_branches b ON b.id=r.branch_id WHERE b.status='DRAFT' LIMIT 1;").Trim()
if ($draft) {
  curl.exe -i "http://localhost:8000/api/v1/cinemas/showtimes/$draft/booking"
  curl.exe -i "http://localhost:8000/api/v1/cinemas/showtimes/$draft/availability"
}
```
Expected both 404 even after promotion. Also ensure legacy HQ001 room/showtime admin operations and booking history work.

## Browser regression
- Customer: open movie list, select a movie, enter schedule, select HQ001 and future date; verify branch on booking page. Test unauthenticated selection and login restore. Wrong branch URL must not show seats.
- Two different customer accounts: both open same showtime; one creates booking without payment; the other must see its seats held after polling, including if selected. After automatic cancellation, seats become available again. Different showtime of same room does not inherit claim. Verify SQL booking_seats and tickets as needed.
- Dev cash POS: pick future HQ001 showtime, create and pay test booking. Verify claimed seats appear as booked, booking CONFIRMED, payment COMPLETED and one ticket per selected seat. No real transfer.
- Check failed network request blocks booking until successful refresh. Check old HQ001 admin management, voucher/concession and payment regression. Verify no public DRAFT exposure.
- Opt-in TestSalesReadClaimsWithDB requires CINEMA_TEST_DSN against a disposable migrated, seeded database; it uses a rolled-back fixture. Default build skips database tests. No claim that these DB tests have run remotely. Gateway and movie RPC unit tests run during local image build.

Before opening HQ002, finish and test staff branch-scoped POS, ticket validation, operational rescheduling and activation policy. Test callback replay, real concurrent booking, voucher, staff RBAC, and two ACTIVE branches in an isolated environment. Phase 7B does not waive the original gate.

## Phase 8A
[POS working branch and scoped reads](MULTI_BRANCH_POS_WORKSPACE.md).
