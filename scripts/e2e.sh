#!/usr/bin/env bash
# Run the Playwright suite against freshly installed E2E databases.
#
#   E2E_SHARDS=N   split the suite into N shards (1-8) that run at the same time,
#                  each in its own environment: database <E2E db>_s<i>
#                  (xhsky_e2e_s1 ...), API port API_PORT+i-1, web port
#                  WEB_PORT+i-1, results under $VERIFY_DIR/shard-<i>. Inside a
#                  shard tests stay sequential (workers: 1): they share one
#                  database and change global state. Default 1: one environment.
#
# The browser origin always follows the E2E web port, so a development
# XHSKY_ORIGIN in .env never applies to the E2E servers.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${E2E_DATABASE_URL:?set E2E_DATABASE_URL in .env}"
: "${XHSKY_ADMIN_PASSWORD:?set XHSKY_ADMIN_PASSWORD in .env}"
: "${XHSKY_BIN:?XHSKY_BIN must point at the xhsky_testfixtures build (make e2e sets it)}"
VERIFY_DIR="${VERIFY_DIR:-/home/work/sky-work/verify-next}"
mkdir -p "$VERIFY_DIR"
shards="${E2E_SHARDS:-1}"
if ! [[ "$shards" =~ ^[1-8]$ ]]; then
  echo "E2E_SHARDS must be 1-8" >&2
  exit 2
fi
api_base="${API_PORT:-8090}"
web_base="${WEB_PORT:-5180}"

# Derive the maintenance connection from the E2E target, including its host/port.
# Validate the disposable database and owner before issuing any DROP statements.
# Line 1 is the maintenance URL; then one line per shard: <database> <connection URL>.
e2e_target="$(SHARDS="$shards" python3 - <<'PYDB'
import os, re
from urllib.parse import urlsplit, urlunsplit, unquote, parse_qsl
url = urlsplit(os.environ['E2E_DATABASE_URL'])
if url.scheme not in ('postgres', 'postgresql') or unquote(url.username or '') != 'xhsky_owner':
    raise SystemExit('E2E_DATABASE_URL must connect as xhsky_owner')
if any(key in ('user', 'dbname') for key, _ in parse_qsl(url.query)):
    raise SystemExit('E2E_DATABASE_URL must not override user or dbname in query parameters')
name = unquote(url.path.removeprefix('/'))
allowed = r'xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?'
if not re.fullmatch(allowed, name):
    raise SystemExit('E2E_DATABASE_URL must name xhsky_e2e or an isolated suffix')
print(urlunsplit(url._replace(path='/postgres')))
shards = int(os.environ['SHARDS'])
for i in range(1, shards + 1):
    shard = name if shards == 1 else (name + '_s%d' % i if name == 'xhsky_e2e' else name + 's%d' % i)
    if not re.fullmatch(allowed, shard):
        raise SystemExit('shard database name too long: ' + shard)
    print(shard, urlunsplit(url._replace(path='/' + shard)))
PYDB
)"
e2e_admin_url="$(sed -n 1p <<<"$e2e_target")"
mapfile -t shard_dbs < <(sed -n '2,$p' <<<"$e2e_target")

reset_db() {
  # Fail if another runner still has connections, rather than terminate its API/worker.
  printf 'Resetting E2E database: %s\n' "$1"
  psql "$e2e_admin_url" -X -q -v ON_ERROR_STOP=1 -v db_name="$1" <<'SQL'
DO $$ BEGIN
  IF current_user <> 'xhsky_owner' THEN
    RAISE EXCEPTION 'E2E reset requires xhsky_owner';
  END IF;
END $$;
SELECT format('DROP DATABASE IF EXISTS %I', :'db_name')
\gexec
SELECT format('CREATE DATABASE %I OWNER xhsky_owner', :'db_name')
\gexec
SQL
}

prepare_db() {
  (
    cd server
    DATABASE_URL="$1" "$XHSKY_BIN" install
    DATABASE_URL="$1" "$XHSKY_BIN" fixtures
  )
}

if [ "$shards" -eq 1 ]; then
  read -r db url <<<"${shard_dbs[0]}"
  reset_db "$db"
  prepare_db "$url"
  export E2E_DATABASE_URL="$url" XHSKY_ORIGIN="http://127.0.0.1:${web_base}"
  trap 'printf "NEED_HOST_E2E\n" | tee "$VERIFY_DIR/r05-need-host-e2e.log"; exit 143' TERM
  cd web
  npm run e2e
  exit
fi

# Sharded run: every port must be free before anything starts.
for ((i = 0; i < shards; i++)); do
  for port in $((api_base + i)) $((web_base + i)); do
    if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
      echo "port $port is in use; choose other API_PORT / WEB_PORT bases" >&2
      exit 2
    fi
  done
done

pids=()
cleanup() {
  for pid in "${pids[@]}"; do
    kill -TERM -- "-$pid" 2>/dev/null || kill -TERM "$pid" 2>/dev/null || true
  done
}
trap 'cleanup; printf "NEED_HOST_E2E\n" | tee "$VERIFY_DIR/r05-need-host-e2e.log"; exit 143' TERM INT

for entry in "${shard_dbs[@]}"; do
  read -r db _ <<<"$entry"
  reset_db "$db"
done
# Installation is independent per database; run it in parallel.
for ((i = 1; i <= shards; i++)); do
  read -r _ url <<<"${shard_dbs[$((i - 1))]}"
  mkdir -p "$VERIFY_DIR/shard-$i"
  prepare_db "$url" >"$VERIFY_DIR/shard-$i/install.log" 2>&1 &
  pids+=($!)
done
for pid in "${pids[@]}"; do
  if ! wait "$pid"; then
    echo "E2E database installation failed; see $VERIFY_DIR/shard-*/install.log" >&2
    exit 1
  fi
done
pids=()

started=$(date +%s)
for ((i = 1; i <= shards; i++)); do
  read -r db url <<<"${shard_dbs[$((i - 1))]}"
  dir="$VERIFY_DIR/shard-$i"
  api=$((api_base + i - 1))
  web=$((web_base + i - 1))
  printf 'Shard %d/%d: database %s, API %d, web %d, log %s/run.log\n' "$i" "$shards" "$db" "$api" "$web" "$dir"
  # Each shard runs in its own process group so an interruption stops its servers too.
  (
    cd web
    E2E_DATABASE_URL="$url" API_PORT="$api" WEB_PORT="$web" XHSKY_ADDR="127.0.0.1:$api" \
      XHSKY_ORIGIN="http://127.0.0.1:$web" VERIFY_DIR="$dir" \
      exec setsid npm run e2e -- --shard="$i/$shards" >"$dir/run.log" 2>&1
  ) &
  pids+=($!)
done

status=0
for ((i = 1; i <= shards; i++)); do
  if wait "${pids[$((i - 1))]}"; then
    printf 'Shard %d/%d finished: passed\n' "$i" "$shards"
  else
    status=1
    printf 'Shard %d/%d finished: FAILED (see %s/shard-%d/run.log)\n' "$i" "$shards" "$VERIFY_DIR" "$i"
  fi
done

VERIFY_DIR="$VERIFY_DIR" SHARDS="$shards" ELAPSED=$(($(date +%s) - started)) python3 - <<'PYSUM'
import json, os
root, shards = os.environ['VERIFY_DIR'], int(os.environ['SHARDS'])
total = {'expected': 0, 'unexpected': 0, 'flaky': 0, 'skipped': 0}
failed = []
def walk(suite):
    for spec in suite.get('specs', []):
        for test in spec.get('tests', []):
            if test.get('status') == 'unexpected':
                failed.append('%s:%s › %s' % (spec.get('file'), spec.get('line'), spec.get('title')))
    for child in suite.get('suites', []):
        walk(child)
for i in range(1, shards + 1):
    report = os.path.join(root, 'shard-%d' % i, 'r05-playwright-report.json')
    try:
        data = json.load(open(report))
    except (OSError, ValueError):
        print('shard %d: no report (%s)' % (i, report))
        continue
    for key in total:
        total[key] += data.get('stats', {}).get(key, 0)
    for suite in data.get('suites', []):
        walk(suite)
m, s = divmod(int(os.environ['ELAPSED']), 60)
print('E2E total over %d shards in %dm%02ds: %d passed, %d failed, %d flaky, %d skipped'
      % (shards, m, s, total['expected'], total['unexpected'], total['flaky'], total['skipped']))
for line in failed:
    print('  FAILED ' + line)
PYSUM
exit "$status"
