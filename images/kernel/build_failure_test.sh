#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# A failed tool must keep its stderr and exit status. The rule also names
# the command so a tool that exits silently leaves a useful diagnostic.
cat >"$TEST_TMPDIR/tar" <<'STUB'
#!/usr/bin/env bash
echo 'cannot unpack toolchain' >&2
exit 42
STUB
chmod +x "$TEST_TMPDIR/tar"
log=$TEST_TMPDIR/stderr
status=0
PATH=$TEST_TMPDIR:$PATH bash "$1" out source cert check llvm packages virtio-amd64 2>"$log" || status=$?
[[ $status == 42 ]]
grep -Fx 'cannot unpack toolchain' "$log"
grep -E 'build.sh:[0-9]+: tar -xf .* failed \(exit 42\)' "$log"
