# Phase 8A — POS working branch

## Scope and rollout decisions
The POS now selects an explicit working cinema. Only ACTIVE branches are selectable. Admins can select all ACTIVE cinemas; non-admin ticket_staff/manager_staff must be active, have both ticket_issue and payment_process, and have an explicit staff_branch_assignments row even for HQ001. The default manager_staff role does not have these two permissions, and no permission is granted automatically. A single eligible cinema is selected automatically; multiple cinemas require a choice. There is no persisted cross-user default. Switching cinema discards selected seats and reloads the schedule, never moves an existing booking.

The old Phase 7B public schedule API remains public. The staff POS uses separate authenticated reads; permissions and membership are rechecked on each request and by Booking Service in its creation transaction. All future sales reads use physical rooms/showtimes and the same durable seat claims as public sales. Pagination is 30 showtimes, sorted by start_time/id. The current database gate still leaves HQ001 as the only ACTIVE cinema. No schema, seed, migration, activation, payment settlement or legacy management API changes.

## API contract
GET /api/v1/admin/cinemas/pos/branches
GET /api/v1/admin/cinemas/pos/{branch}/showtimes?page=1
GET /api/v1/admin/cinemas/pos/{branch}/showtimes/{showtime}/booking
GET /api/v1/admin/cinemas/pos/{branch}/showtimes/{showtime}/availability

No JWT => 401; malformed branch UUID => 400 after authentication; missing staff permission/assignment => 403; assigned but DRAFT, or showtime not found in requested active branch => 404. Admin has no assignment requirement but cannot select DRAFT. POS reads return no customer data. Gateway already forwards /api/v1/admin/cinemas/*.

POST /api/v1/bookings now requires branch_id when booking_type=OFFLINE. ONLINE remains compatible without it. The branch_id is only an equality check against the branch derived from showtime, room and mapping; it is never the source of the booking snapshot. Mismatch => 403, no offline branch => 400. Existing transaction, seat locks and payment/stock rules remain. Deploy booking-service and frontend together because an older POS client does not submit branch_id.

After payment the UI fetches the confirmed booking and verifies its branch before showing success. Payment authorization still requires the offline booking owner, role and membership (admin bypass follows existing policy). Ticket search/printing and mark-used endpoints retain the old contract for this incremental upgrade; branch-scoping those endpoints and ticket-validation atomicity belong to Phase 8B/8C and must be completed before activation.

## Local build and deploy
No migration needed. Finish any pending test checkout before replacing services.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build cinema-service booking-service frontend
```
The cinema and booking Dockerfiles already run Go unit tests. The opt-in DB tests skip unless explicitly configured against a disposable DB. Stop if build fails.
```powershell
docker compose stop api-gateway
docker compose up -d --no-deps --no-build --force-recreate cinema-service booking-service frontend
docker compose start api-gateway
docker compose restart nginx
docker compose ps -a
```

## Acceptance tests
1. Anonymous GET /api/v1/admin/cinemas/pos/branches returns 401.
2. Log in as admin, open Bán vé tại quầy. HQ001 is the single automatically selected ACTIVE branch; HQ002/HQ003/HQ004 must not appear. A future HQ001 showtime opens with branch, room, seat layout and live committed seat availability.
3. Log in as a test ticket_staff assigned HQ001. The same branch is available. Inspect DevTools Network: POS list/detail/availability 200; POST /api/v1/bookings includes branch_id and booking_type OFFLINE. Do not expose bearer tokens in logs/screenshots.
4. On a dedicated test staff account, remove the assignment in the cinema admin screen. Refresh POS with that staff: no eligible branches. Previously open POS selection cannot create a booking; the protected API returns 403. Restore the test assignment afterward. No role edits needed. A default manager_staff without both permissions cannot sell.
5. Admin/assigned staff cannot open a DRAFT branch through the POS endpoints. For a safe mismatch test, use DevTools to repeat a GET for a known active showtime with wrong branch; do not send a real payment or mutate a live booking. Missing branch/offline mismatch are covered by unit tests; an optional POST rejection test should use an isolated dev fixture and no funds.
6. Create a new HQ001 offline booking in development, choose two available seats and optional popcorn/drink, confirm CASH. Verify the branch label at checkout and on success, one payment, two tickets, matching amounts, and existing print/receipt functionality.
7. Verify public customer booking still works. Test no payment on a pending booking and confirm automatic cancellation and stock release.
8. Confirm all branches except HQ001 remain DRAFT. No need to update tables manually.

The test file cinema-service/pos_read_test.go includes anonymous/invalid UUID route checks and an opt-in rollback test for actual assignment membership, revocation, admin and DRAFT. The booking-service/internal/services/pos_scope_test.go tests selected branch comparison. These tests are supplied, not run in ChatGPT; full build and runtime validation remain on the local machine. More than one ACTIVE branch is not tested in this phase.

## Phase 8B
[Branch-scoped ticket lookup and printing](MULTI_BRANCH_TICKET_PRINTING.md).
