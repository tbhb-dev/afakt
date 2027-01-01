#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
tool="$PWD/$1"
# Stage only first-party packages, even when the checkout has vendor/.
cp -RL api cmd internal pdk sdk test "$TEST_TMPDIR/"
cp go.mod .go-arch-lint.yml "$TEST_TMPDIR/"
cd "$TEST_TMPDIR"

# plant FOLDER IMPORT: add a file with this import to the folder's package.
planted=0
plant() {
  planted=$((planted + 1))
  printf 'package %s\nimport _ "%s"\n' "$(basename "$1")" "$2" >"$1/planted_$planted.go"
}

# The code has no violation, and a command may import the one below it.
plant internal/cmd/afakt/server go.tbhb.dev/afakt/internal/cmd/afakt/server/start
"$tool" check --output-color=false

# One run finds all of these, because each takes as long as the whole code needs.
# COMPONENT FOLDER IMPORT
cases="domain_workload internal/domain/workload go.tbhb.dev/afakt/internal/support/errs
cmdutil internal/cmdutil go.tbhb.dev/afakt/internal/adapter/outbound/nats
af_root internal/cmd/af/root go.tbhb.dev/afakt/internal/bootstrap/server
af_version internal/cmd/af/version go.tbhb.dev/afakt/internal/cmd/afakt/server/start
afakt internal/cmd/afakt/afakt go.tbhb.dev/afakt/internal/cmd/af/root
afakt_start internal/cmd/afakt/server/start go.tbhb.dev/afakt/internal/cmd/af/version
afakt_start internal/cmd/afakt/server/start go.tbhb.dev/afakt/internal/adapter/outbound/nats
afakt_worker_start internal/cmd/afakt/worker/start go.tbhb.dev/afakt/internal/bootstrap/worker
afakt_healthcheck internal/cmd/afakt/server/healthcheck go.tbhb.dev/afakt/internal/bootstrap/server"
# The server contains no worker and starts no virtual machine.
cases+="
boot_server internal/bootstrap/server go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider
boot_server internal/bootstrap/server go.temporal.io/sdk/worker"
# Adapters don't import each other, and an edge from or to one package allows
# nothing for its neighbors.
cases+="
out_nats internal/adapter/outbound/nats go.tbhb.dev/afakt/internal/adapter/outbound/egress
app_update internal/app/update go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest
pdk_bytesize pdk/go/bytesize go.tbhb.dev/afakt/internal/domain/workload
pdk_bytesize pdk/go/bytesize go.tbhb.dev/afakt/pdk/go/health
pdk_bytesize pdk/go/bytesize golang.org/x/sys/windows
domain_typeid internal/domain/typeid go.tbhb.dev/afakt/internal/domain/workload
control internal/adapter/control go.tbhb.dev/afakt/api/server/v1"
# The worker's code must not reach the Linux sandbox.
cases+="
boot_worker internal/bootstrap/worker go.tbhb.dev/afakt/internal/driver/linux/vmsandbox"

while read -r _ folder import; do
  plant "$folder" "$import"
done <<<"$cases"
if "$tool" check --output-color=false >result 2>&1; then
  echo "the planted imports gave no violation" >&2
  exit 1
fi
cat result
missed=0
while read -r component _ import; do
  if ! grep -qF "Component $component shouldn't depend on $import" result; then
    echo "no violation for $component, which imports $import" >&2
    missed=1
  fi
done <<<"$cases"
exit "$missed"
