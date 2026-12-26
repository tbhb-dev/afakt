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

# local_time PATH: writes a Go file whose line 5 uses time.Local.
local_time() {
  file "$1" <<<$'import "time"\n\nvar Zone = time.Local'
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
file internal/support/files/files.go <<'GO'
import "os"

func Open(name string) (*os.File, error) {
  return os.Open(name)
}
GO
local_time internal/app/update/other.go
local_time internal/other/local.go
local_time internal/other/internal/app/update/update.go

# Accepted.
file "$registryhttp/remote.go" <<<'import _ "oras.land/oras-go/v2/registry/remote"'
client "$vmimagetest"
file internal/app/files/files.go <<'GO'
import (
  "os"

  "go.tbhb.dev/afakt/internal/support/files"
)

func Open(name string) (*os.File, error) {
  return files.Open(name)
}
GO
file internal/app/files/cancel.go <<'GO'
import "context"

func Check(ctx context.Context) error {
  return ctx.Err()
}
GO
file internal/app/update/update.go <<<$'import "time"\n\nfunc Local(t time.Time) string { return t.Local().Format(time.TimeOnly) }'

no_retry="import '$retry' is not allowed from list 'all files': use faults.Retry (fault-handling-005) (depguard)"
no_client="use of \`http.Client\` forbidden because \"use faults.NewHTTPClient inside faults.Call or faults.Retry\" (forbidigo)"
no_local="usage of time.Local (gosmopolitan)"
no_wrap="error returned from external package is unwrapped: sig: func os.Open(name string) (*os.File, error) (wrapcheck)"
LC_ALL=C sort >"$tmp/expected" <<EXPECTED
$registryhttp/retry.go:3: $no_retry
$registryhttp/retry_test.go:3: $no_retry
internal/support/vmimagetest/client.go:5: $no_client
$vmimagetest/other/client.go:5: $no_client
internal/other/$vmimagetest/client.go:5: $no_client
internal/app/update/other.go:5: $no_local
internal/other/local.go:5: $no_local
internal/other/internal/app/update/update.go:5: $no_local
internal/support/files/files.go:6: $no_wrap
EXPECTED

# golangci-lint keeps its lock in TMPDIR, where another run could hold it, and
# without the two limits it leaves out repeated findings.
status=0
(
  cd "$module"
  export HOME="$tmp/home" TMPDIR="$tmp/tmp" GOFLAGS=-mod=mod GOWORK=off CGO_ENABLED=0
  "$golangci_lint" run --config "$module/.golangci.yml" --enable-only depguard,forbidigo,gosmopolitan,wrapcheck \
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
