#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

runner=${TEST_SRCDIR:?}/${SCRIPT_RLOCATIONPATH:?}
export RULES_SMOKE_WORKSPACE=rules/example
export RULES_SMOKE_COMMANDS='query //...'
export BIT_WORKSPACE_DIR=${TEST_TMPDIR:?}/mirror/$RULES_SMOKE_WORKSPACE
mkdir -p "$BIT_WORKSPACE_DIR"

# Observe the environment at the nested Bazel invocation. Distinguish an
# unset variable from an explicitly empty value. Each command names the repository to
# the remote cache.
export BIT_BAZEL_BINARY=$TEST_TMPDIR/bazel
cat >"$BIT_BAZEL_BINARY" <<'MOCK'
#!/usr/bin/env bash
[[ $* == *' shutdown' ||
  " $* " == *' --remote_header=Bazel-Cache-Repository=tbhb-dev/afakt '* ]] || exit 1
printf 'GOPROXY=%s\n' "${GOPROXY-<unset>}"
MOCK
chmod +x "$BIT_BAZEL_BINARY"

check_proxy() {
  local actual
  actual=$(GOPROXY="$1" "$runner")
  if [[ $actual != "GOPROXY=$2" ]]; then
    echo "For GOPROXY=$1, expected GOPROXY=$2, got '$actual'" >&2
    exit 1
  fi
}

check_proxy off '<unset>'
check_proxy direct direct
check_proxy '' ''
proxy='https://proxy.example.com,direct'
check_proxy "$proxy" "$proxy"

mkdir -p "$TEST_TMPDIR/mirror/third_party"
printf '%s\n' mirror >"$TEST_TMPDIR/mirror/third_party/zig-downloader.cfg"
cat >>"$BIT_BAZEL_BINARY" <<'MOCK'
test "$(cat ../../third_party/zig-downloader.cfg)" = mirror
MOCK
check_proxy off '<unset>'
