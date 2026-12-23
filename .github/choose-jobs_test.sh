#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks which jobs choose-jobs.sh picks for a diff of each kind.
set -euo pipefail
script=$PWD/.github/choose-jobs.sh
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
export RUNNER_TEMP=$scratch GITHUB_OUTPUT=$scratch/output GITHUB_EVENT_NAME=pull_request
export PATH="$scratch:$PATH" BASE_SHA

# Stand in for Bazel: name the sources of each set of targets. Keep Git real.
cat >"$scratch/bazel" <<'MOCK'
#!/usr/bin/env bash
[[ -z ${FAIL_QUERY:-} ]] || exit 1
case "$*" in
*//images/vm-base:vm-base*) echo //cmd/afakt-workload:main.go ;;
*//cmd/afakt\ +*) printf '%s\n' //internal/app:app.go //internal/app:BUILD.bazel ;;
*//images/kernel:*) printf '%s\n' //images/kernel:common.config //internal/guest/rpc:rpc.go ;;
*//images/base-alpine:unlinked_*) echo //cmd/af:main.go ;;
*hostile_test*) echo //internal/adapter/outbound/vmsandbox:launcher.go ;;
*boottest_test*) printf '%s\n' //internal/adapter/outbound/vmsandbox:launcher.go \
  //internal/adapter/outbound/cloudhypervisor/boottest:images.txt ;;
*) exit 1 ;;
esac
MOCK
chmod +x "$scratch/bazel"

checks=(binary kernel hostile boot agents vz vendor gazelle gazelle_js jobs_test select_test images_test
  prune_test previews_test)
git init -q "$scratch/repo"
cd "$scratch/repo"
git config user.name Test
git config user.email test@example.org
git config commit.gpgsign false
mkdir -p internal/app internal/leaf
touch internal/app/BUILD.bazel internal/app/app.go internal/app/old.go
git add .
git commit -qm base

# chosen CHECK...: exactly these checks are true for the current change.
chosen() {
  : >"$GITHUB_OUTPUT"
  bash "$script" "${checks[@]}" >/dev/null
  diff -u <(if (($#)); then printf '%s=true\n' "$@"; fi) <(grep '=true$' "$GITHUB_OUTPUT" || true)
}
# change PATH CHECK...: a change to PATH alone picks these checks.
change() {
  BASE_SHA=$(git rev-parse HEAD)
  mkdir -p "$(dirname "$1")"
  echo changed >>"$1"
  git add .
  git commit -qm change
  chosen "${@:2}"
}

# One Go package, in the binary and outside it.
change internal/app/app.go binary gazelle
change internal/leaf/leaf.go gazelle
# One page.
change docs/src/content/docs/page.md
change go.mod binary vz vendor gazelle
change vendor/example.org/mod/mod.go vendor gazelle
# The VM image and the hypervisor's driver.
change images/kernel/common.config kernel
change internal/guest/rpc/rpc.go kernel gazelle
change internal/adapter/outbound/vmsandbox/launcher.go hostile boot gazelle
change internal/adapter/outbound/cloudhypervisor/boottest/images.txt boot
change MODULE.bazel binary kernel hostile boot agents vz gazelle gazelle_js
change design/a.tsx gazelle_js
change .github/release/prune.py binary vz images_test prune_test
# What vz.yml's jobs build and run.
change cmd/afakt-workload/main.go binary vz gazelle
change images/vm-base/boot.swift vz
change .github/workflows/vz.yml binary vz
# The image with the agents, its base, and the program in the base.
change images/workload-alpine/version_test.sh agents
change images/base-alpine/rootfs.sh agents
change cmd/af/main.go binary agents gazelle
# The workflow itself picks everything, and so does a push.
change .github/workflows/ci.yml "${checks[@]}"
change README.md
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main chosen "${checks[@]}"
# A push of another branch chooses by its diff.
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/topic chosen

# A deleted file counts for its package.
BASE_SHA=$(git rev-parse HEAD)
git rm -q internal/app/old.go
git commit -qm delete
chosen binary gazelle

# A failed query or a missing base runs everything that it can't rule out.
change internal/leaf/leaf.go gazelle
FAIL_QUERY=1 chosen binary kernel hostile boot agents vz gazelle
BASE_SHA=missing chosen "${checks[@]}" 2>/dev/null
echo 'choose-jobs: every choice matched'
