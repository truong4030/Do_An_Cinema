# Update an existing Phase 10 installation. Run from the project root.
[CmdletBinding()]
param([switch]$TestOnly)
$ErrorActionPreference = 'Stop'
$services = @(
  'cinema-service', 'user-service', 'auth-service', 'movie-service',
  'booking-service', 'payment-service', 'concession-service', 'voucher-service',
  'analytics-service', 'chatbot', 'frontend'
)
function Assert-Phase11Command([string]$Step) {
  if ($LASTEXITCODE -ne 0) { throw "$Step failed (exit $LASTEXITCODE). Check the output above." }
}

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
  $smoke = Get-Content -Raw -Encoding UTF8 -LiteralPath '.\docs\tests\cinema_access_smoke.sql'
  docker compose exec -T postgres psql -X -U postgres -d cinema_app -v ON_ERROR_STOP=1 -c "SELECT 'cinema_begin_operations(text,text,text)'::regprocedure"
  Assert-Phase11Command 'PostgreSQL and Phase 10 preflight'
  if (-not $TestOnly) {
    docker compose --parallel 1 --progress plain build migrate @services
    Assert-Phase11Command 'Build'
    docker compose stop api-gateway
    Assert-Phase11Command 'Stop API gateway'
    try {
      docker compose run --rm --no-deps migrate branch-access
      Assert-Phase11Command 'Phase 11 migration'
    } catch {
      docker compose start api-gateway
      throw
    }
    # Keep the gateway offline during replacement. Rerun if a service failed to start.
    docker compose up -d --no-deps --no-build --force-recreate @services
    Assert-Phase11Command 'Service update (gateway stopped, retry after fixing the error)'
    docker compose up -d --no-deps --no-build api-gateway
    Assert-Phase11Command 'Start API gateway'
    docker compose restart nginx
    Assert-Phase11Command 'Refresh nginx'
  }
  $smoke | docker compose exec -T postgres psql -X -U postgres -d cinema_app -v ON_ERROR_STOP=1 -P pager=off
  Assert-Phase11Command 'Access smoke test'
  docker compose exec -T postgres psql -X -U postgres -d cinema_app -v ON_ERROR_STOP=1 -P pager=off -c "SELECT count(*) AS staff_conflicts FROM (SELECT u.id FROM users u JOIN roles r ON r.id=u.role_id JOIN staff_branch_assignments a ON a.user_id=u.id WHERE r.name='ticket_staff' GROUP BY u.id HAVING count(*)>1) q"
  Assert-Phase11Command 'Check assignments'
  docker compose ps @services api-gateway nginx
  Assert-Phase11Command 'Compose status'
} finally {
  Pop-Location
}
