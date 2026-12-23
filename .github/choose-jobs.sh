#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: choose-jobs.sh CHECK...
# Chooses which of the named CI checks the change from BASE_SHA to HEAD needs,
# and writes CHECK=true or CHECK=false to GITHUB_OUTPUT. A push to main needs
# every check. So does a change to the workflow or to this script, and a change
# that the script can't read.
set -euo pipefail

work=$(mktemp -d "${RUNNER_TEMP:?}/choose.XXXXXXXX")
all=false
if [[ ${GITHUB_EVENT_NAME:?} == push && ${GITHUB_REF:?} == refs/heads/main ]] ||
  ! git -c core.quotePath=false diff --raw --no-renames "${BASE_SHA:-}" HEAD >"$work/raw"; then
  all=true
  : >"$work/raw"
fi
cut -f2- "$work/raw" >"$work/changed"
awk -F'\t' '$1 ~ / D$/ { print $2 }' "$work/raw" >"$work/deleted"

# touches PATTERN...: a changed path matches one of them. A * matches / too.
touches() {
  local path pattern
  while IFS= read -r path; do
    for pattern; do
      # shellcheck disable=SC2053 # The right side is a pattern.
      [[ $path != $pattern ]] || return 0
    done
  done <"$work/changed"
  return 1
}

# The files that the whole build graph reads.
global() {
  touches '*MODULE.bazel*' '*WORKSPACE*' '*REPO.bazel' '*bazelrc*' '*.bazelversion' \
    '*.bazeliskrc' '*.bazelignore'
}

# feeds TARGETS: the change reaches a file that the targets build from. A
# failed query can't rule that out.
feeds() {
  local path dir
  bazel query --config=ci --output=label \
    "let d = deps($1) in kind('source file', \$d) + buildfiles(\$d)" >"$work/sources" || return 0
  sed -n '\|^//|{s|^//||; s|^:||; s|:|/|; p;}' "$work/sources" >"$work/paths"
  ! grep -Fxqf "$work/paths" "$work/changed" || return 0
  # The query can't name a deleted file, so its package counts.
  while IFS= read -r path; do
    dir=$(dirname "$path")
    while [[ $dir != . && ! -f $dir/BUILD.bazel ]]; do dir=$(dirname "$dir"); done
    [[ $dir == . ]] || ! awk -v d="$dir/" 'index($0, d) == 1 { found = 1 } END { exit !found }' \
      "$work/paths" || return 0
  done <"$work/deleted"
  return 1
}

needs() {
  case $1 in
  # The macOS and Windows jobs. A change under rules/ can change how they build.
  binary)
    global || touches '.github/*' 'cmd/*' BUILD.bazel go.mod go.sum 'rules/*' ||
      feeds '//cmd/afakt + //cmd/afakt:afakt_test + //cmd/afakt-workload:signed +
        //internal/adapter/outbound/secretstore:secretstore_test +
        //internal/adapter/outbound/vmprovider:vmprovider_test +
        //internal/adapter/outbound/hcs:hcs_test'
    ;;
  # What goes into the guest images, and the Linux hypervisor's driver.
  kernel)
    global || touches .github/release/with-btf-tools.sh ||
      feeds '//images/kernel:virtio-amd64_boot_test + //images/vm-base:amd64 +
        //images/vm-base:arm64 + //images/vm-base:hyperv-amd64 +
        //internal/adapter/outbound/cloudhypervisor:all'
    ;;
  # vz.yml's jobs: the guest, the Mac's supervisor and what the workflow runs.
  vz)
    global || touches .github/workflows/vz.yml '.github/release/*' '.github/actions/remote-cache/*' \
      'images/vm-base/*' go.mod go.sum 'rules/*' ||
      feeds '//images/vm-base:arm64 + //images/vm-base:vm-base + //cmd/afakt-workload:signed +
        //internal/bootstrap/worker:worker_test +
        //internal/bootstrap/localworkload:localworkload_test +
        //internal/adapter/outbound/vz/boottest:boottest_test +
        //images/base-alpine:af_arm64_v8_test + //images/base-ubuntu:af_arm64_v8_test +
        //images/base-alpine:user_arm64_v8_test'
    ;;
  hostile) global || feeds //internal/adapter/outbound/vmsandbox/hostile:hostile_test ;;
  # The Linux driver's boot test: the driver, the launcher and the pinned guest.
  boot) global || feeds //internal/adapter/outbound/cloudhypervisor/boottest:boottest_test ;;
  # The tests of the image with the coding agents. The query names its base
  # alone, because a query of the image itself would download the agents.
  agents)
    global || touches 'images/workload-alpine/*' 'images/base-alpine/*' 'rules/*' ||
      feeds '//images/base-alpine:unlinked_amd64 + //images/base-alpine:unlinked_arm64_v8'
    ;;
  vendor)
    touches go.mod go.sum 'vendor/*' third_party/vendor.sh third_party/analyzers.go rules/go/go.mod
    ;;
  gazelle) touches '*.go' '*.proto' '*BUILD' '*BUILD.bazel' '*.bzl' go.mod go.sum '*MODULE.bazel*' ;;
  gazelle_js)
    touches '*.[cm][jt]s' '*.[jt]s' '*.[jt]sx' '*package.json' '*pnpm-lock.yaml' '*tsconfig*.json' \
      '*BUILD' '*BUILD.bazel' '*.bzl' '*MODULE.bazel*'
    ;;
  jobs_test) touches '.github/choose-jobs*' '.github/merge-queue*' ;;
  select_test) touches '.github/actions/affected-targets/*' ;;
  images_test) touches '.github/release/*' internal/adapter/outbound/vmprovider/images.sh ;;
  prune_test) touches '.github/release/*prune*' ;;
  previews_test) touches '.github/previews/*' '.github/workflows/previews-*' ;;
  *)
    echo "choose-jobs: unknown check $1" >&2
    exit 2
    ;;
  esac
}

! touches .github/workflows/ci.yml .github/choose-jobs.sh || all=true
for check; do
  value=false
  if [[ $all == true ]] || needs "$check"; then value=true; fi
  echo "$check=$value" | tee -a "${GITHUB_OUTPUT:?}"
done
