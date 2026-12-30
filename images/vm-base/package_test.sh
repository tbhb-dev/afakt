#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

# The image build pulls Alpine by digest and tries a second registry when Docker
# Hub fails. A stand-in for docker fails the first FAIL_PULLS pulls.
package="$PWD/$1"
cd "$TEST_TMPDIR"
mkdir bin
cat >bin/docker <<'SH'
#!/bin/sh
echo "$*" >>"$CALLS"
if [ "$1" = pull ]; then
  n=$(cat "$COUNT" 2>/dev/null || echo 0)
  echo $((n + 1)) >"$COUNT"
  [ "$n" -ge "$FAIL_PULLS" ]
  exit
fi
for arg in "$@"; do
  case $arg in
  *:/out) out=${arg%:/out} ;;
  *:/input:ro) ls "${arg%:/input:ro}" >"$CALLS.input" ;;
  esac
done
touch "$out/SHA256SUMS" "$out/architecture" "$out/base" "$out/kernel" "$out/initrd"
SH
printf '#!/bin/sh\nexit 0\n' >bin/sleep
chmod +x bin/docker bin/sleep
for file in guest init launch runc containerd shim extra; do : >$file; done
echo 'url = ".../opencontainers/runc/releases/download/v1.3.0/runc.amd64"' >MODULE.bazel
printf '#!/bin/sh\necho v2.1.0\n' >version.sh
echo 'require github.com/containerd/containerd/v2 v2.1.0' >go.mod
echo 'true' >build
digest=sha256:4b7ce07002c69e8f3d704a9c5d6fd3053be500b7f1c69fc0d80990c2ad8dd412

run() {
  FAIL_PULLS=$1
  : >calls
  rm -f count
  status=0
  PATH="$PWD/bin:$PATH" CALLS="$PWD/calls" COUNT="$PWD/count" FAIL_PULLS=$FAIL_PULLS \
    sh "$package" amd64 guest init build out.tar launch runc MODULE.bazel version.sh go.mod \
    containerd shim extra >/dev/null 2>&1 || status=$?
}

run 0
test "$status" -eq 0
grep -q "^pull .* docker.io/library/alpine@$digest" calls
grep -q "^run .* docker.io/library/alpine@$digest " calls

# Only an image with the new guest programs gets afakt-guest.
if grep -qx afakt-guest calls.input; then exit 1; fi
: >agent
export AFAKT_GUEST=agent
run 0
unset AFAKT_GUEST
test "$status" -eq 0
grep -qx afakt-guest calls.input

# Docker Hub fails once: the mirror gives the same digest.
run 1
test "$status" -eq 0
grep -q "^run .* mirror.gcr.io/library/alpine@$digest " calls

# Both fail in the first round, and Docker Hub comes back in the second.
run 2
test "$status" -eq 0
grep -q "^run .* docker.io/library/alpine@$digest " calls

# Three rounds of failures end the build without a run.
run 6
test "$status" -ne 0
! grep -q "^run " calls
