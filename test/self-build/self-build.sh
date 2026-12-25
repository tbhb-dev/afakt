#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Build afakt from its public GitHub repository inside a local afakt workload,
# then inspect and run the built binary. The workload deletes itself (--rm).
set -euo pipefail

if (($# > 2)); then
  echo "usage: $0 [AFAKT] [REF]" >&2
  exit 2
fi

afakt=${1:-afakt}
ref=${2:-main}

if [[ -z $afakt || -z $ref || $ref == -* ]]; then
  echo "usage: $0 [AFAKT] [REF]" >&2
  exit 2
fi

if ! command -v "$afakt" >/dev/null 2>&1; then
  echo "==> start workload" >&2
  echo "self-build: afakt program not found: $afakt" >&2
  exit 127
fi

read -r -d '' guest_script <<'GUEST' || true
set -euo pipefail
trap 'exit 130' INT
trap 'exit 143' TERM

step() { printf '==> %s\n' "$*"; }

ref=$1
cd /workspace
export USER=builder HOME=/workspace/h PATH=/workspace:$PATH
mkdir -p "$HOME" sb

step "clone afakt ($ref)"
mkdir afakt
git -C afakt init -q
git -C afakt remote add origin https://github.com/tbhb-dev/afakt.git
git -C afakt fetch -q --depth 1 origin "$ref"
git -C afakt checkout -q --detach FETCH_HEAD
echo "afakt at $(git -C afakt log -1 --format='%h %s')"

step "read bazelisk from mise.lock"
bazelisk_meta=$(python3 - <<'PY'
import platform
import tomllib

arch = {"aarch64": "arm64", "arm64": "arm64", "x86_64": "x64", "amd64": "x64"}.get(
    platform.machine()
)
if arch is None:
    raise SystemExit(f"unsupported architecture: {platform.machine()}")
key = f"platforms.linux-{arch}"
with open("afakt/mise.lock", "rb") as f:
    tool = tomllib.load(f)["tools"]["bazelisk"]
tool = tool[0] if isinstance(tool, list) else tool
entry = tool[key]
print(entry["url"], entry["checksum"].removeprefix("sha256:"))
PY
)
read -r url sum <<<"$bazelisk_meta"
[[ -n $url && $sum =~ ^[0-9a-f]{64}$ ]]

step "download and verify bazelisk"
curl -sSfL -o bazelisk "$url"
echo "$sum  bazelisk" | sha256sum -c --quiet
chmod +x bazelisk

step "configure bazel"
# Spread Bazel's files over both 2 GiB disks (/tmp on scratch, /workspace on
# work), because one is too small. Bigger disks are planned in RFC-0001
# (workload storage); remove these lines once workloads get them.
cat >"$HOME/.bazelrc" <<'RC'
startup --output_base=/tmp/out
common --sandbox_base=/workspace/sb --jobs=1 --repository_cache= --repo_contents_cache=/workspace/contents
RC

step "build //cmd/afakt"
cd afakt
time bazelisk build //cmd/afakt

step "run built afakt"
file -b .bazel-bin/cmd/afakt/afakt_/afakt | cut -c1-90
.bazel-bin/cmd/afakt/afakt_/afakt version
GUEST

echo "==> start workload ($afakt, $ref)"
exec "$afakt" workload run --local --rm --image buildpack-deps:stable -- \
  bash -c "$guest_script" bash "$ref"
