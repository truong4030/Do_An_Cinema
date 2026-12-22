# Read-only. Never print a webhook key, bank account, payload or request header.
[CmdletBinding()]
param([ValidatePattern('^[0-9]{1,19}$')][string]$TransactionId)

$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $missing = $false
    $flags = docker compose exec -T payment-service sh -c 'echo TOKEN=${SEPAY_WEBHOOK_TOKEN:+SET} ACCOUNT=${SEPAY_RECEIVER_ACCOUNT:+SET} BANK=${SEPAY_RECEIVER_BANK:+SET}'
    if ($LASTEXITCODE -ne 0) { throw 'Cannot inspect payment-service. Check docker compose ps.' }
    $variables = [ordered]@{ TOKEN = 'SEPAY_WEBHOOK_TOKEN'; ACCOUNT = 'SEPAY_RECEIVER_ACCOUNT'; BANK = 'SEPAY_RECEIVER_BANK' }
    foreach ($key in $variables.Keys) {
        if (($flags -split ' ') -contains "$key=SET") {
            Write-Host "$($variables[$key]) OK"
        } else {
            Write-Warning "$($variables[$key]) MISSING"
            $missing = $true
        }
    }
    if ($missing) {
        Write-Warning 'Check the project-root .env and shell overrides. Run docker compose up -d --no-deps --force-recreate payment-service'
    }
    # An empty, unsigned POST must never create a payment. 401 tests routing
    # and the presence of authentication only, not the actual SePay key.
    foreach ($port in 8086,8000,80) {
        $url = "http://127.0.0.1:$port/api/v1/payments/webhooks/sepay"
        $code = curl.exe -sS --noproxy '*' --max-time 6 -o NUL -w '%{http_code}' -X POST -H 'Content-Type: application/json' --data '{}' $url
        Write-Host "Port $port HTTP $code (expected 401 without a key)"
        if ($LASTEXITCODE -ne 0 -or $code -ne '401') { $missing = $true }
    }
    if ($TransactionId) {
        $sql = @'
WITH matches AS (
    SELECT 'PAYMENT' AS entry, booking_id, amount, NULL::text AS reason
      FROM payments WHERE transaction_id = :'txid'
    UNION ALL
    SELECT 'REVIEW ' || status, booking_id, amount, reason
      FROM cinema_payment_reviews WHERE transaction_id = :'txid'
)
SELECT m.entry, c.code, b.status AS booking, p.status AS payment, m.amount, m.reason,
       (SELECT count(*) FROM tickets t WHERE t.booking_id=m.booking_id) AS tickets
  FROM matches m LEFT JOIN bookings b ON b.id=m.booking_id
  LEFT JOIN payments p ON p.booking_id=b.id
  LEFT JOIN cinema_booking_branches x ON x.booking_id=b.id
  LEFT JOIN cinema_branches c ON c.id=x.branch_id;
'@
        $sql | docker compose exec -T postgres psql -U postgres -d cinema_app -X -P pager=off -v ON_ERROR_STOP=1 -v "txid=$TransactionId"
        if ($LASTEXITCODE -ne 0) { throw 'Could not read local payment records.' }
        Write-Host 'Zero rows only means no local transaction match. Do not transfer again based on this result.'
    }
    if ($missing) { throw 'Check the configuration or route warnings above.' }
    Write-Host 'Local checks passed. Confirm the recipient and webhook settings in SePay separately.'
} finally {
    Pop-Location
}
