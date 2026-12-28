#!/usr/bin/env bash
# No database connection settings are accepted from the caller. All destructive
# operations target only services in the new, disposable Compose project.
set -Eeuo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
TMP=$(mktemp -d)
PROJECT="ember-it-$(basename "$TMP" | tr '[:upper:].' '[:lower:]-')"
COMPOSE=(docker compose --project-name "$PROJECT" --file "$HERE/compose.yaml")

dc() { "${COMPOSE[@]}" "$@"; }
clean() { dc down -v --remove-orphans; }
on_exit() {
  local result=$?
  trap - EXIT
  if (( result != 0 )); then dc logs --no-color --tail=80 || true; fi
  clean || result=1
  rm -f "$TMP/expected" "$TMP/response"
  rmdir "$TMP"
  exit "$result"
}
trap on_exit EXIT

sql() { dc exec -T db psql -X -qAt -v ON_ERROR_STOP=1 -U fixture -d "$@"; }
cache() { dc exec -T cache redis-cli --raw -n 1 "$@"; }
migrate() { local migration; for migration in "$HERE"/../../backend/migrations/*.sql; do sql "$1" < "$migration"; done; }
expect() { if [[ $1 != "$2" ]]; then printf '%s: expected %q, got %q\n' "$3" "$2" "$1" >&2; exit 1; fi; }
http() {
  local got
  got=$(curl --silent --show-error --connect-timeout 2 --max-time 4 -o "$TMP/response" -w '%{http_code}' "$API$1")
  expect "$got" "$2" "HTTP $1"
  expect "$(cat "$TMP/response")" "{\"status\":\"$3\"}" "body $1"
}

dc build api ledger-test
for round in 1 2 3; do
  dc up -d --wait --wait-timeout 90
  API="http://$(dc port api 8080)"
  curl -fsS --retry 8 --retry-connrefused --retry-delay 1 "$API/healthz" >/dev/null
  http /healthz 200 alive
  http /readyz 503 not_ready
  expect "$(sql postgres -c "SELECT count(*) FROM pg_database WHERE datname IN ('case_write','case_empty')")" 0 'cold databases'
  expect "$(cache DBSIZE)" 0 'cold cache'

  migrate arena
  stamp=$(sql arena -c 'SELECT applied_at FROM schema_migrations WHERE version=1')
  migrate arena
  expect "$(sql arena -c 'SELECT count(*) FROM schema_migrations')" 6 'repeat migration'
  expect "$(sql arena -c 'SELECT applied_at FROM schema_migrations WHERE version=1')" "$stamp" 'original migration timestamp'
  http /readyz 200 ready
  if [[ $round == 1 ]]; then
    dc run --rm --no-deps ledger-test
    python3 "$HERE/check-chest.py" "$API"
  fi

  # Case A: seed real backend storage and the disposable test cache.
  sql postgres -c 'CREATE DATABASE case_write TEMPLATE template0'
  migrate case_write
  sql case_write -c "CREATE TABLE test_samples (value text PRIMARY KEY); INSERT INTO test_samples VALUES ('sentinel')"
  expect "$(sql case_write -c 'SELECT value FROM test_samples')" sentinel 'fixture write'
  expect "$(cache SET fixture sentinel)" OK 'cache write'

  # Case B: same physical services, a distinct DB and the reset test Redis index.
  expect "$(cache GET fixture)" sentinel 'fixture present before reset'
  expect "$(cache FLUSHDB SYNC)" OK 'reset isolated Redis DB 1'
  sql postgres -c 'CREATE DATABASE case_empty TEMPLATE template0'
  migrate case_empty
  sql case_empty -c 'CREATE TABLE test_samples (value text PRIMARY KEY)'
  expect "$(sql case_empty -c 'SELECT count(*) FROM test_samples')" 0 'fresh test DB'
  expect "$(sql case_write -c 'SELECT count(*) FROM test_samples')" 1 'original fixture preserved'
  expect "$(cache EXISTS fixture)" 0 'cache isolation'
  expect "$(cache DBSIZE)" 0 'empty cache'

  # Deliberately leave residue: next start must be clean without an initial flush.
  expect "$(cache SET dirty_from_previous_start yes)" OK 'cross-start guard'
  live_code=$(curl -sS -o /dev/null -w '%{http_code}' "$API/healthz")
  ready_code=$(curl -sS -o /dev/null -w '%{http_code}' "$API/readyz")
  migrations=$(sql arena -c 'SELECT count(*) FROM schema_migrations')
  original=$(sql case_write -c 'SELECT count(*) FROM test_samples')
  isolated=$(sql case_empty -c 'SELECT count(*) FROM test_samples')
  cache_fixture=$(cache EXISTS fixture)
  signature="alive=$live_code ready=$ready_code migrations=$migrations write=$original isolated=$isolated cache_fixture=$cache_fixture"
  if [[ $round == 1 ]]; then printf '%s\n' "$signature" > "$TMP/expected"; fi
  expect "$signature" "$(cat "$TMP/expected")" 'cold-start result'
  echo "cold-start $round PASS: $signature"
  if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then echo "- Cold start $round: \`$signature\`" >> "$GITHUB_STEP_SUMMARY"; fi
  clean
done
