#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs the store contracts and the server's secret tests against Postgres 18 and
# PgBouncer in transaction mode. Both test programs skip without a database, so
# this fails when anything it needs is missing, and when either program skips.
# Bazel's cache can't see the version of PgBouncer, which comes from the host.
set -euo pipefail

die() {
  echo "$1" >&2
  exit 1
}

store=${1:?} server=${2:?}
export PATH="$PATH:/usr/sbin:/usr/bin"
scratch=$(mktemp -d "${TEST_TMPDIR:?}/store.XXXXXX")
pooler_port=6543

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
pooler_pid=
cleanup() {
  [[ -z $pooler_pid ]] || kill "$pooler_pid" 2>/dev/null || true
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

echo '"postgres" ""' >"$scratch/users"
printf '%s\n' '[databases]' "* = host=127.0.0.1 port=$port" '[pgbouncer]' \
  'listen_addr = 127.0.0.1' "listen_port = $pooler_port" 'unix_socket_dir =' 'auth_type = trust' \
  'auth_user = postgres' 'auth_dbname = postgres' "auth_file = $scratch/users" \
  'pool_mode = transaction' 'default_pool_size = 4' \
  "pidfile = $scratch/pid" "logfile = $scratch/log" >"$scratch/ini"
pgbouncer --daemon "$scratch/ini"
pooler_pid=$(<"$scratch/pid")
listening=false
for _ in {1..30}; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$pooler_port") 2>/dev/null; then
    listening=true
    break
  fi
  sleep 1
done
$listening || die "PgBouncer isn't listening, see its log in $scratch/log"

export AFAKT_TEST_POSTGRES="host=127.0.0.1 port=$port user=postgres dbname=postgres sslmode=disable"
export AFAKT_TEST_PGBOUNCER="host=127.0.0.1 port=$pooler_port sslmode=disable"
export AFAKT_TEST_SERVER_POSTGRES="${AFAKT_TEST_POSTGRES/dbname=postgres/dbname=afakt_server_test}"
"$store" -rapid.checks=40 -rapid.nofailfile -test.v | tee "$scratch/store.out"
"$server" -rapid.nofailfile -test.v | tee "$scratch/server.out"
if grep -q -- '--- SKIP' "$scratch/store.out" "$scratch/server.out"; then
  die "a test skipped, so it didn't reach the database"
fi
