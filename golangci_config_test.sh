#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs the pinned golangci-lint with this repository's .golangci.yml on a small
# module of its own, and compares every finding with the ones expected here.

set -euo pipefail

golangci_lint="$PWD/$1"
config="$PWD/.golangci.yml"

# golangci-lint resolves symlinks in the config's path but not in source paths,
# and the exclusions match the paths relative to the config.
tmp=$(cd "$TEST_TMPDIR" && pwd -P)
module="$tmp/module"
mkdir -p "$module" "$tmp/home" "$tmp/tmp"
cp -L "$config" "$module/.golangci.yml"

# file PATH: writes a Go file from stdin, in a package named after its folder.
file() {
  local dir=${1%/*}
  mkdir -p "$module/$dir"
  {
    printf 'package %s\n\n' "${dir##*/}"
    cat
  } >"$module/$1"
}

# client DIR: writes a Go file whose line 5 names http.Client.
client() {
  file "$1/client.go" <<<$'import "net/http"\n\nvar Client http.Client'
}

retry='oras.land/oras-go/v2/registry/remote/retry'
registryhttp=internal/adapter/outbound/registryhttp
vmimagetest=internal/adapter/outbound/vmimage/vmimagetest

# A stand-in for the registry library, so that the test needs no network.
cat >"$module/go.mod" <<'MOD'
module go.tbhb.dev/afakt

go 1.27

require oras.land/oras-go/v2 v2.0.0

replace oras.land/oras-go/v2 => ./oras
MOD
file oras/registry/remote/remote.go </dev/null
file oras/registry/remote/retry/retry.go </dev/null
printf 'module oras.land/oras-go/v2\n\ngo 1.27\n' >"$module/oras/go.mod"

# Refused.
file "$registryhttp/retry.go" <<<"import _ \"$retry\""
file "$registryhttp/retry_test.go" <<<"import _ \"$retry\""
client internal/support/vmimagetest
client "$vmimagetest/other"
client "internal/other/$vmimagetest"
file internal/folders/shared.go <<<$'import "os"\n\nfunc Shared() error { return os.Mkdir("shared", 0o750) }'

# Accepted.
file "$registryhttp/remote.go" <<<'import _ "oras.land/oras-go/v2/registry/remote"'
client "$vmimagetest"
file internal/folders/private.go <<<$'import "os"\n\nfunc Private() error { return os.MkdirAll("private", 0o700) }'

no_retry="import '$retry' is not allowed from list 'all files': use faults.Retry (fault-handling-005) (depguard)"
no_client="use of \`http.Client\` forbidden because \"use faults.NewHTTPClient inside faults.Call or faults.Retry\" (forbidigo)"
LC_ALL=C sort >"$tmp/expected" <<EXPECTED
internal/folders/shared.go:5: G301: Expect directory permissions to be 0700 or less (gosec)
$registryhttp/retry.go:3: $no_retry
$registryhttp/retry_test.go:3: $no_retry
internal/support/vmimagetest/client.go:5: $no_client
$vmimagetest/other/client.go:5: $no_client
internal/other/$vmimagetest/client.go:5: $no_client
EXPECTED

# golangci-lint keeps its lock in TMPDIR, where another run could hold it, and
# without the two limits it leaves out repeated findings.
status=0
(
  cd "$module"
  export HOME="$tmp/home" TMPDIR="$tmp/tmp" GOFLAGS=-mod=mod GOWORK=off CGO_ENABLED=0
  "$golangci_lint" run --config "$module/.golangci.yml" --enable-only depguard,forbidigo,gosec \
    --max-issues-per-linter=0 --max-same-issues=0 \
    --show-stats=false --output.text.print-issued-lines=false ./...
) >"$tmp/output" 2>"$tmp/log" || status=$?

# Leave out the column.
sed -E 's/^([^:]+:[0-9]+):[0-9]+: /\1: /' "$tmp/output" | LC_ALL=C sort >"$tmp/found"
same=true
diff "$tmp/expected" "$tmp/found" || same=false
if [[ $status != 1 || $same != true ]]; then
  echo "golangci-lint exited with $status. Expected 1, and the findings marked < but not the ones marked >." >&2
  cat "$tmp/log" >&2
  exit 1
fi
