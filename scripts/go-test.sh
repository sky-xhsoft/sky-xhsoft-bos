#!/usr/bin/env bash
# Run Go tests with one fresh, disposable database per package so packages cannot
# leak rows into each other, and so packages can run in parallel. Each package database
# is copied from a template that was installed once per run
# (xhsky_test_tpl), matching the "installed database" precondition tests rely on.
#
#   TEST_DATABASE_URL  base URL; its database must be xhsky_test (or a suffix)
#   GO_TEST_JOBS       packages run concurrently (default 4)
#   GO_TEST_TIMEOUT    per-package go test timeout (default 150m; internal/app alone takes ~90m with -race)
#   KEEP_TEST_DBS=1    keep each package database after the run for inspection
#   GO_TEST_DB_TAG     optional tag (a letter then a-z0-9, up to 4 chars) put in front of the
#                      template and package database suffixes (xhsky_test_tpl<tag>,
#                      xhsky_test_<tag><pkg>), so concurrent runs do not drop each other's
#                      databases; unset keeps the default names
#   Extra arguments are passed to go test (e.g. -run TestX). Packages default to ./...;
#   set GO_TEST_PKGS="./internal/store ./internal/meta" to narrow.
set -euo pipefail
cd "$(dirname "$0")/../server"
: "${TEST_DATABASE_URL:?set TEST_DATABASE_URL in .env}"
export GOPATH="${GOPATH:-/tmp/xh-sky-go}" GOMODCACHE="${GOMODCACHE:-/tmp/xh-sky-gomod}" GOCACHE="${GOCACHE:-/tmp/xh-sky-gocache}"
jobs="${GO_TEST_JOBS:-4}"
timeout="${GO_TEST_TIMEOUT:-150m}"
logs="$(mktemp -d "${TMPDIR:-/tmp}/xh-sky-go-test.XXXXXX")"
export GO_TEST_ARGS="$*" GO_TEST_TIMEOUT="$timeout" GO_TEST_LOGS="$logs"

# Validate the base URL and derive the maintenance connection (same host, /postgres).
# Until the deployment renames its .env, a pre-rename bos_next_test base URL is
# mapped to the same suffix under xhsky_test; only the database name changes.
urls="$(python3 - <<'PY'
import os, re
from urllib.parse import urlsplit, urlunsplit, unquote
url = urlsplit(os.environ['TEST_DATABASE_URL'])
if unquote(url.username or '') not in ('xhsky_owner', 'bos_owner'):
    raise SystemExit('TEST_DATABASE_URL requires the test database owner')
name = re.sub(r'^bos_next_test', 'xhsky_test', unquote(url.path.removeprefix('/')))
if not re.fullmatch(r'xhsky_test(_[a-z][a-z0-9]{0,15})?', name):
    raise SystemExit('TEST_DATABASE_URL must name xhsky_test or an isolated suffix')
print(urlunsplit(url._replace(path='/postgres')))
print(urlunsplit(url._replace(path='/' + name)))
PY
)"
export XHSKY_TEST_ADMIN_URL="${urls%%$'\n'*}" TEST_DATABASE_URL="${urls#*$'\n'}"

db_url() {
  python3 -c 'import os,sys
from urllib.parse import urlsplit, urlunsplit
u = urlsplit(os.environ["TEST_DATABASE_URL"]); print(urlunsplit(u._replace(path="/" + sys.argv[1])))' "$1"
}
export -f db_url
admin_sql() { PGOPTIONS="-c client_min_messages=warning" psql "$XHSKY_TEST_ADMIN_URL" -X -q -v ON_ERROR_STOP=1 "$@" >/dev/null; }
export -f admin_sql

tag="${GO_TEST_DB_TAG:-}"
if [ -n "$tag" ] && ! [[ "$tag" =~ ^[a-z][a-z0-9]{0,3}$ ]]; then
  echo "GO_TEST_DB_TAG must be 1-4 chars of a-z0-9, starting with a letter" >&2; exit 2
fi
export GO_TEST_DB_TAG="$tag"
template="xhsky_test_tpl${tag}"
admin_sql -c "DROP DATABASE IF EXISTS $template" -c "CREATE DATABASE $template"
cleanup_template() {
  [ "${KEEP_TEST_DBS:-}" = 1 ] || admin_sql -c "DROP DATABASE IF EXISTS $template" || true
}
trap cleanup_template EXIT
go build -tags xhsky_testfixtures -o "$logs/xh-sky" ./cmd/xh-sky
DATABASE_URL="$(db_url "$template")" "$logs/xh-sky" install
export XHSKY_TEST_TEMPLATE="$template"

# shellcheck disable=SC2086
packages="$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ${GO_TEST_PKGS:-./...})"
[ -n "$packages" ] || { echo "no test packages"; exit 0; }

run_package() {
  local pkg="$1" rel suffix db url status
  rel="${pkg#xh-sky/server/}"
  rel="${rel#internal/}"
  suffix="$(printf '%s' "$rel" | tr -cd 'a-z0-9' | cut -c1-14)"
  case "$suffix" in [a-z]*) ;; *) suffix="p$suffix" ;; esac
  # Database names must match store.IsTestDatabase: one suffix of at most 16 chars.
  suffix="$(printf '%s%s' "$GO_TEST_DB_TAG" "$suffix" | cut -c1-16)"
  db="xhsky_test_${suffix}"
  url="$(db_url "$db")"
  admin_sql -c "DROP DATABASE IF EXISTS $db" -c "CREATE DATABASE $db TEMPLATE $XHSKY_TEST_TEMPLATE"
  status=0
  case "$rel" in
    app|catalog|meta|published)
      DATABASE_URL="$url" "$GO_TEST_LOGS/xh-sky" fixtures >"$GO_TEST_LOGS/$suffix.log" 2>&1 || status=$? ;;
  esac
  # shellcheck disable=SC2086
  if [ "$status" -eq 0 ]; then
    DATABASE_URL="$url" go test -race -count=1 -timeout "$GO_TEST_TIMEOUT" $GO_TEST_ARGS "$pkg" \
    >>"$GO_TEST_LOGS/$suffix.log" 2>&1 || status=$?
  fi
  if [ "${KEEP_TEST_DBS:-}" != 1 ]; then
    admin_sql -c "DROP DATABASE IF EXISTS $db" 2>/dev/null || true
  fi
  tail -n 1 "$GO_TEST_LOGS/$suffix.log"
  [ "$status" -eq 0 ] || { echo "FAILED $pkg (log: $GO_TEST_LOGS/$suffix.log)"; return 1; }
}
export -f run_package

status=0
printf '%s\n' $packages | xargs -P "$jobs" -I{} bash -c 'run_package "$@"' _ {} || status=$?
if [ "$status" -ne 0 ]; then
  echo "Go tests failed; per-package logs in $logs"
  grep -h -- '--- FAIL' "$logs"/*.log || true
  exit 1
fi
echo "Go tests passed ($(printf '%s\n' $packages | wc -l) packages); logs in $logs"
