#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Run from a disposable source copy with a private absolute AFAKT_VM_ASSETS
# containing the signed sibling, base assets, OCI fixture and its digest file.
set -euo pipefail
vm=${AFAKT_VM_ASSETS:?}
test ! -e "$vm/db" && test ! -e "$vm/run" || exit 1
cd internal
# Inject only in the test copy. Fail if a crash boundary moves.
cut_at() {
  python3 - "$@" <<'PY'
import pathlib, sys
path, name, anchor, side = sys.argv[1:]
p = pathlib.Path(path)
src = p.read_text()
assert src.count(anchor) == 1, anchor
for package in ("os", "syscall"):
    if f'"{package}"' not in src:
        src = src.replace("import (", f'import (\n"{package}"', 1)
kill = f'if os.Getenv("CUT")=="{name}" {{ syscall.Kill(os.Getpid(),syscall.SIGKILL); select{{}} }}'
if name == "spawn":
    kill = 'os.WriteFile(os.Getenv("AFAKT_VM_ASSETS")+"/child",[]byte(strconv.Itoa(cmd.Process.Pid)),0600)\n' + kill
parts = [anchor, kill] if side == "after" else [kill, anchor]
p.write_text(src.replace(anchor, "\n".join(parts)))
PY
}
a=workflow/activities/agent.go
l=app/workload/lease.go
p=adapter/outbound/vmprovider/provider_darwin.go
cut_at "$a" queued 'launch, err = queue(ctx, snapshot, requestID)' after
cut_at "$a" placing 'return placed && err == nil, errors.Join(err)' before
cut_at "$a" saved 'launch.WorkloadID = workload.ID' after
cut_at "$a" linked 'if session != nil && session.Owner().LaunchID == launchID {' before
cut_at "$l" requested 'err = session.transition(ctx, workload.Provision)' before
cut_at "$l" provision 'err = session.boot(ctx, provider, spec)' before
cut_at "$p" locked 'err := os.WriteFile(filepath.Join(dir, "spec"), data, privateFile)' before
cut_at "$p" spec 'err = cmd.Start()' before
cut_at "$p" spawn 'handle.child = cmd.Process' before
cut_at "$p" started 'err = handle.ready(ctx)' before
cut_at "$l" healthy 'return s.transition(ctx, workload.Booted)' before
cut_at "$l" booted 'session.monitor(ctx)' before
cut_at "$a" bound 'agents.sessions[workloadID] = session' after
cp bootstrap/server/testdata/crash.go.txt bootstrap/server/crash_test.go
go test -c -o "$vm/probe" ./bootstrap/server
for cut in queued admitted placing placed saved linked requested provision locked spec spawn started healthy booted bound ack ended; do
  echo "$cut"
  : >"$vm/child"
  status=0
  CUT="$cut" "$vm/probe" -test.run '^TestCrash$' || status=$?
  test "$status" = 137
  "$vm/probe" -test.run '^TestCrash$'
  mv "$vm/db" "$vm/$cut.db"
  mv "$vm/run" "$vm/$cut.run"
done
