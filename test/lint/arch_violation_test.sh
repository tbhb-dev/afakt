#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
tool="$PWD/$1"
# Stage only first-party packages, even when the checkout has vendor/.
cp -RL api cmd internal test "$TEST_TMPDIR/"
cp go.mod .go-arch-lint.yml "$TEST_TMPDIR/"
cd "$TEST_TMPDIR"
"$tool" check --output-color=false
echo "package workload" >internal/domain/workload/violation.go
echo 'import _ "go.tbhb.dev/afakt/internal/support/errs"' >>internal/domain/workload/violation.go
if "$tool" check --output-color=false >result 2>&1; then
  echo "domain imported support without a violation" >&2
  exit 1
fi
cat result
grep -q "Component domain_workload shouldn't depend on go.tbhb.dev/afakt/internal/support/errs" result

rm internal/domain/workload/violation.go
echo "package cmdutil" >internal/cmdutil/violation.go
echo 'import _ "go.tbhb.dev/afakt/internal/adapter/outbound/nats"' >>internal/cmdutil/violation.go
if "$tool" check --output-color=false >result 2>&1; then
  echo "cmdutil imported an adapter without a violation" >&2
  exit 1
fi
cat result
grep -q "Component cmdutil shouldn't depend on go.tbhb.dev/afakt/internal/adapter/outbound/nats" result

rm internal/cmdutil/violation.go
echo "package root" >internal/cmd/af/root/violation.go
echo 'import _ "go.tbhb.dev/afakt/internal/bootstrap/server"' >>internal/cmd/af/root/violation.go
if "$tool" check --output-color=false >result 2>&1; then
  echo "af imported a server without a violation" >&2
  exit 1
fi
grep -q "Component af_root shouldn't depend on go.tbhb.dev/afakt/internal/bootstrap/server" result

rm internal/cmd/af/root/violation.go
echo "package afakt" >internal/cmd/afakt/afakt/violation.go
echo 'import _ "go.tbhb.dev/afakt/internal/cmd/af/root"' >>internal/cmd/afakt/afakt/violation.go
if "$tool" check --output-color=false >result 2>&1; then
  echo "afakt imported af without a violation" >&2
  exit 1
fi
grep -q "Component afakt shouldn't depend on go.tbhb.dev/afakt/internal/cmd/af/root" result

rm internal/cmd/afakt/afakt/violation.go
fixture() {
  printf 'package %s\nimport _ "go.tbhb.dev/afakt/internal/%s"\n' "${1##*/}" "$2" >"internal/cmd/$1/fixture.go"
}
fixture afakt/server cmd/afakt/server/start
"$tool" check --output-color=false
fixture afakt/server/start cmd/af/version
fixture afakt/worker/start bootstrap/worker
fixture afakt/server/healthcheck bootstrap/server
fixture af/version cmd/afakt/server/start
echo 'import _ "go.tbhb.dev/afakt/internal/adapter/outbound/nats"' >>internal/cmd/afakt/server/start/fixture.go
if "$tool" check --output-color=false >result 2>&1; then
  exit 1
fi
cat result
grep -q "Component afakt_start shouldn't depend on go.tbhb.dev/afakt/internal/cmd/af/version" result
grep -q "Component afakt_start shouldn't depend on go.tbhb.dev/afakt/internal/adapter/outbound/nats" result
grep -q "Component af_version shouldn't depend on go.tbhb.dev/afakt/internal/cmd/afakt/server/start" result
grep -q "Component afakt_healthcheck shouldn't depend on go.tbhb.dev/afakt/internal/bootstrap/server" result
grep -q "Component afakt_worker_start shouldn't depend on go.tbhb.dev/afakt/internal/bootstrap/worker" result

# The server contains no worker and starts no virtual machine.
rm internal/cmd/*/*/fixture.go internal/cmd/*/*/*/fixture.go
"$tool" check --output-color=false
cat >internal/bootstrap/server/violation.go <<'GO'
package server

import _ "go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
import _ "go.temporal.io/sdk/worker"
GO
if "$tool" check --output-color=false >result 2>&1; then
  echo "the server imported a worker without a violation" >&2
  exit 1
fi
cat result
grep -q "Component boot_server shouldn't depend on go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider" result
grep -q "Component boot_server shouldn't depend on go.temporal.io/sdk/worker" result
rm internal/bootstrap/server/violation.go

# COMPONENT FOLDER IMPORT: adapters don't import each other, and an edge from or
# to one package allows nothing for its neighbors.
cases="out_nats internal/adapter/outbound/nats internal/adapter/outbound/egress
app_update internal/app/update internal/adapter/outbound/secretstore/secretstoretest
domain_typeid internal/domain/typeid internal/domain/workload
control internal/adapter/control api/server/v1"
while read -r _ folder import; do
  printf 'package %s\nimport _ "go.tbhb.dev/afakt/%s"\n' "${folder##*/}" "$import" >"$folder/violation.go"
done <<<"$cases"
if "$tool" check --output-color=false >result 2>&1; then
  echo "imports of siblings and neighbors gave no violation" >&2
  exit 1
fi
cat result
while read -r component folder import; do
  grep -q "Component $component shouldn't depend on go.tbhb.dev/afakt/$import" result
  rm "$folder/violation.go"
done <<<"$cases"

# The worker's code must not reach the Linux sandbox.
echo "package worker" >internal/bootstrap/worker/violation.go
echo 'import _ "go.tbhb.dev/afakt/internal/driver/linux/vmsandbox"' >>internal/bootstrap/worker/violation.go
if "$tool" check --output-color=false >result 2>&1; then
  echo "the worker imported the sandbox without a violation" >&2
  exit 1
fi
cat result
grep -q "Component boot_worker shouldn't depend on go.tbhb.dev/afakt/internal/driver/linux/vmsandbox" result
