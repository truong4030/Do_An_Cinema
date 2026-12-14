# Phase 7A — Branch-aware booking and payment integrity

## Scope and compatibility
HQ001 is still the only ACTIVE cinema. The Phase 6B promotion manifest and frozen room/showtime guards remain intact; there is no activation endpoint. This is the financial/booking core, not an assertion that multiple ACTIVE branches have passed end-to-end tests. Legacy room/showtime APIs remain HQ001-scoped. Full staff ticket lookup, QR validation and POS branch selector follow in Phase 8; analytics and chatbot multi-branch expansion follow later.

### Transactional booking
- Resolve branch from showtime, room mapping, rooms.branch_id and ACTIVE branch; do not accept branch from browser as truth. Check ACTIVE user and DB permission booking_create for ONLINE, ticket_issue and staff membership for OFFLINE (admin bypass). Staff booking detail uses membership plus ticket_view or ticket_issue. Online customer detail is owner-only (authorized staff/admin can view in assigned branch). Legacy own booking history retained; scope-sensitive staff search/scan still needs Phase 8.
- Lock showtime/room for share, requested seat rows for update in stable ID order. Read canonical prices from showtimes.base_price, seat multiplier 1/1.5/2.5; verify customer total and record immutable booking_seats. Check claims in bookings + booking_seats and existing tickets on primary, including pending holds. DB trigger serializes competing claims even if Redis expires; any existing ticket for same showtime/seat blocks resale until explicit refund/reissue policy.
- Existing Redis key names retain showtime and seat UUIDs (already globally unique across branches), preserving worker and seat-map compatibility. Unique lock token with compare-and-delete Lua prevents a timed-out request deleting a new request's lock. Redis is a cache, PostgreSQL owns claims. No Redis flush needed.
- Both ONLINE and OFFLINE unpaid bookings now expire after 5 minutes; expired booking is CANCELLED and pending payment FAILED. Existing voucher/concession reconciliation releases reservations on terminal unpaid cancellation. Offline countdown shown in UI. Historical stale unpaid offline bookings may be cancelled by the existing expiry worker when new version starts.

### Payment and tickets
- Add unique booking_id and unique normalized provider reference per payment method. Migration preflight fails rather than deleting/merging duplicate historical payments. Views cinema_branch_payments and cinema_branch_tickets attribute branch through immutable cinema_booking_branches; no duplicated branch column in payments or tickets.
- Lock booking first, payment second. Payment creation/completion checks active branch/room, scheduled future showtime, checkout status, 5-minute deadline, exact persisted seat prices, voucher reservation owner/scope/amount and concession reserved total. Existing cart/checkout mutations remain frozen after payment creation. Offline owner requires live ticket_issue and payment_process plus assignment for writes, admin bypass. No payment data from another user's booking. Provider payload removed from public payment response.
- Complete payment, confirm booking, create exactly the booking_seats tickets and insert PAYMENT_COMPLETED outbox row **in one transaction**. Replay uses the existing payment, SQL finalization is idempotent and verifies exact seat set. A failed ticket write rolls back payment completion. No unpaid ticket or paid cancellation through normal state update. Historical seed tickets with no booking_seats retained; they are not valid new checkout/payment fixtures.
- SePay still requires SEPAY_WEBHOOK_TOKEN, and now requires SEPAY_RECEIVER_ACCOUNT from repository-root .env (actual account configured in SePay and matching current QR receiver). Missing receiver config returns HTTP 503; wrong account/outgoing/malformed transfers rejected. Do not commit or print the secrets. Exact QH booking reference, amount and transaction id checked under lock; repeated identical completed callback succeeds without another event/ticket. Amount/state/reference conflicts and unmatched incoming references recorded in cinema_payment_reviews as OPEN; webhook returns review_required only after durable review. No automatic refunds or resolution UI.
- Crypto is temporarily disabled at both API and UI. Existing code/history remains but no new crypto settlement until a server-issued quote and trusted recipient, chain, on-chain amount and booking binding are implemented. VND transfer and authorized cash/manual VND at POS remain supported.
- Worker reads primary booking, seats and payment rather than trusting event payload. Booking-created cache TTL is bounded by original expiry; paid cache by actual showtime end. Worker recovers old compatible paid events idempotently and retries payment notification failure with 15s step backoff, up to 5 failures. Financial truth independent of email/push; notifications remain at-least-once and may duplicate. Failed notifications need review; no claim of exactly-once email delivery. Legacy event without authoritative booking_seats is not silently reconstructed.

### Frontend
Checkout, payment, booking history and booking success show branch metadata from booking snapshot. Booking success requires CONFIRMED status; no unverified email delivery claim. POS payment countdown and expired-state controls. Old crypto UI is disabled without transferring funds.

## Deploy in local development
Before deployment stop customer traffic and ensure no current booking/payment in progress, including blockchain transfers. Verify the root .env contains SEPAY_RECEIVER_ACCOUNT=<actual receiving account> and existing SEPAY_WEBHOOK_TOKEN if using automatic bank transfer. Cash testing can run without SePay credentials. Do not change existing JWT secrets or real receiver values in Git.
```powershell
git status
git pull --ff-only origin feature/multi-branch-cinema
git log -1 --oneline
docker compose --parallel 1 --progress plain build migrate booking-service payment-service worker-service frontend
```
Dockerfiles run booking and payment unit tests before build. Opt-in DB tests skip by default.
```powershell
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT booking_id,count(*) FROM payments GROUP BY booking_id HAVING count(*)>1;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT payment_method,count(*) AS duplicates FROM payments WHERE transaction_id IS NOT NULL AND btrim(transaction_id)<>'' GROUP BY payment_method,lower(btrim(transaction_id)) HAVING count(*)>1;"
```
Both queries must return zero rows; if not, stop and reconcile historical data, do not delete automatically.
```powershell
docker compose stop api-gateway booking-service payment-service worker-service voucher-service concession-service
docker compose exec -T postgres pg_dump -U postgres -d cinema_app -Fc -f /tmp/hq_before_payment_integrity.dump
docker compose cp postgres:/tmp/hq_before_payment_integrity.dump ../hq_before_payment_integrity.dump
Get-Item ..\hq_before_payment_integrity.dump
docker compose exec -T postgres pg_restore -l /tmp/hq_before_payment_integrity.dump
docker compose up --no-deps --no-build --force-recreate --exit-code-from migrate migrate
Get-Content -Raw .\docs\tests\cinema_payment_integrity_smoke.sql | docker compose exec -T postgres psql -U postgres -d cinema_app -v ON_ERROR_STOP=1
```
Each command must succeed. Smoke test inserts only rolled-back fixtures; expect PASS notices and final ROLLBACK. Sequence IDs may advance, no real payments. If any failure stop before recreating services, share error. Do not run down/reset or delete volumes.
```powershell
docker compose up -d --no-deps --no-build --force-recreate booking-service payment-service worker-service frontend
docker compose start voucher-service concession-service
docker compose ps -a
docker compose start api-gateway
docker compose restart nginx
```
Gateway paths unchanged. Test public HQ001 schedule (use an actual future date) HTTP 200 and HQ002 HTTP 404. Admin/ticket_staff assigned HQ001 with ticket_issue and payment_process: use a dev cash transaction at box office for a future showtime, choose seats and optional concessions, confirm once; retry/poll, verify one payment and exact ticket count. No real funds needed for SQL/integration tests. For online voucher and bank transfer, use provider sandbox or isolated fixtures only. Do not send fabricated callbacks to real payment environment.
```powershell
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT c.code,b.id,b.booking_type,b.status,p.status AS payment_status,b.total_amount,p.amount,(SELECT count(*) FROM booking_seats s WHERE s.booking_id=b.id) AS seats,(SELECT count(*) FROM tickets t WHERE t.booking_id=b.id) AS tickets FROM bookings b JOIN cinema_booking_branches x ON x.booking_id=b.id JOIN cinema_branches c ON c.id=x.branch_id LEFT JOIN payments p ON p.booking_id=b.id ORDER BY b.created_at DESC LIMIT 10;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT booking_id,branch_id,status,amount,payment_method FROM cinema_branch_payments ORDER BY payment_date DESC LIMIT 10;"
docker compose exec -T postgres psql -U postgres -d cinema_app -P pager=off -c "SELECT status,reason,count(*) FROM cinema_payment_reviews GROUP BY status,reason ORDER BY status,reason;"
```
For confirmed new checkout, seats=tickets, amount=total_amount, payment COMPLETED. Verify expiration and concession/voucher release with no payment. Confirm another account cannot read/pay booking and staff without assignment cannot create OFFLINE. Verify no promoted DRAFT showtime is bookable. Inspect notification retries independently of financial status.

### Optional integration tests
Only against a disposable migrated/seeded DB without running workers/real payment traffic. BOOKING_TEST_DSN enables TestConcurrentSeatClaimsWithDB, PAYMENT_TEST_DSN enables TestPaymentReplayWithDB. They create and clean isolated fixtures; do not point to cinema_app in the active environment. The tests and SQL smoke are supplied, not executed in ChatGPT. No compiler, DB integration or live Docker results claimed. Phase 7A is code-ready for local validation, not production-ready or proof that multi-active sales work.

## Phase 7B
[Branch-aware public sales reads and RPC scope](MULTI_BRANCH_SALES_READS.md).
