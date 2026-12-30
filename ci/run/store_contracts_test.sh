#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs the store contracts, the server's secret tests, and the PostgreSQL tests of the
# database and events packages and of the modules' stores against Postgres 18 and PgBouncer
# in transaction mode. The test programs skip without a database, so this fails when anything it needs is missing,
# and when a program skips.
# Bazel's cache can't see the version of PgBouncer, which comes from the host.
set -euo pipefail

die() {
  echo "$1" >&2
  exit 1
}

store=${1:?} server=${2:?}
shift 2
export PATH="$PATH:/usr/sbin:/usr/bin"
scratch=$(mktemp -d "${TEST_TMPDIR:?}/store.XXXXXX")
pooler_pid=

# fail_pooler WHY: say why PgBouncer isn't up, with what it wrote, and fail.
fail_pooler() {
  echo "$1" >&2
  cat "$scratch/stdout" "$scratch/log" >&2 2>/dev/null || true
  exit 1
}

command -v docker >/dev/null || die "docker is missing"
command -v pgbouncer >/dev/null || die "pgbouncer is missing: install Ubuntu's package"

# Only downloads get another try: a failed one costs the merge queue every run behind it.
image=postgres:18.7@sha256:5bf055c7e002b432aea71501b03b09c53097f68e4456a87529efb48637fae579
for attempt in 1 2 3; do
  status=0
  docker pull --quiet "$image" >/dev/null || status=$?
  ((status == 0)) && break
  ((attempt == 3)) && exit "$status"
  sleep 10
done

db=$(docker run -d --rm -p 127.0.0.1::5432 -e POSTGRES_HOST_AUTH_METHOD=trust "$image")
cleanup() {
  if [[ -n $pooler_pid ]]; then
    kill "$pooler_pid" 2>/dev/null || true
    wait "$pooler_pid" 2>/dev/null || true
  fi
  docker stop "$db" >/dev/null
}
trap cleanup EXIT

ready=false
for _ in {1..30}; do
  if docker exec "$db" pg_isready -h 127.0.0.1 -U postgres; then
    ready=true
    break
  fi
  sleep 1
done
$ready || die "Postgres didn't start"
port=$(docker port "$db" 5432/tcp)
port=${port##*:}
[[ -n $port ]] || die "Postgres has no port"
# A server takes the whole database it's given, so its tests have their own.
docker exec "$db" createdb -h 127.0.0.1 -U postgres afakt_server_test

# Ubuntu's package starts a pgbouncer.service of its own, so take a port that nothing
# listens on, and not a fixed one.
candidates=$(shuf -i 20000-29999 -n 50)
pooler_port=
for candidate in $candidates; do
  if ! (exec 3<>"/dev/tcp/127.0.0.1/$candidate") 2>/dev/null; then
    pooler_port=$candidate
    break
  fi
done
[[ -n $pooler_port ]] || die "no free port for PgBouncer"

echo '"postgres" ""' >"$scratch/users"
printf '%s\n' '[databases]' "* = host=127.0.0.1 port=$port" '[pgbouncer]' \
  'listen_addr = 127.0.0.1' "listen_port = $pooler_port" 'unix_socket_dir =' 'auth_type = trust' \
  'auth_user = postgres' 'auth_dbname = postgres' "auth_file = $scratch/users" \
  'pool_mode = transaction' 'default_pool_size = 4' \
  "logfile = $scratch/log" >"$scratch/ini"
# Not as a daemon: the parent of a daemon returns before the child has written anything,
# and this way the script knows its process and sees it end.
pgbouncer "$scratch/ini" >"$scratch/stdout" 2>&1 &
pooler_pid=$!
listening=false
for _ in {1..30}; do
  kill -0 "$pooler_pid" 2>/dev/null || fail_pooler "PgBouncer ended at its start"
  if (exec 3<>"/dev/tcp/127.0.0.1/$pooler_port") 2>/dev/null; then
    listening=true
    break
  fi
  sleep 1
done
$listening || fail_pooler "PgBouncer isn't listening on port $pooler_port"

export AFAKT_TEST_POSTGRES="host=127.0.0.1 port=$port user=postgres dbname=postgres sslmode=disable"
export AFAKT_TEST_PGBOUNCER="host=127.0.0.1 port=$pooler_port sslmode=disable"
export AFAKT_TEST_SERVER_POSTGRES="${AFAKT_TEST_POSTGRES/dbname=postgres/dbname=afakt_server_test}"
# With coverage on, each program writes the same go.cover in the outputs folder, and the
# next would overwrite it. So set each one aside, and join them at the end, with one mode
# line.
profile=${TEST_UNDECLARED_OUTPUTS_DIR:-$scratch}/go.cover
programs=0
# run PROGRAM [FLAG...]: run one test program, and keep what it writes.
run() {
  programs=$((programs + 1))
  "$@" -test.v | tee "$scratch/$programs.out"
  if [[ -f $profile ]]; then mv "$profile" "$scratch/$programs.cover"; fi
}
run "$store" -rapid.checks=40 -rapid.nofailfile
run "$server" -rapid.nofailfile
for program in "$@"; do
  run "$program"
done
for cover in "$scratch"/*.cover; do
  [[ -f $cover ]] || continue
  if [[ -f $profile ]]; then
    tail -n +2 "$cover" >>"$profile"
  else
    cp "$cover" "$profile"
  fi
done
if grep -q -- '--- SKIP' "$scratch"/*.out; then
  die "a test skipped, so it didn't reach the database"
fi
