#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: choose-jobs.sh CHECK...
# Chooses which of the named CI checks the change from BASE_SHA to HEAD needs,
# and writes CHECK=true or CHECK=false to GITHUB_OUTPUT. A push to main needs
# every check. So does a change to the workflow or to this script, and a change
# that the script can't read. The check `mac` is narrow on a pull request alone.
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

# paths QUERY: writes the files that the query names to $work/paths.
paths() {
  bazel query --config=ci --output=label "$1" >"$work/sources" &&
    sed -n '\|^//|{s|^//||; s|^:||; s|:|/|; p;}' "$work/sources" >"$work/paths"
}

# feeds TARGETS: the change reaches a file that the targets build from. A
# failed query can't rule that out.
feeds() {
  local path dir
  paths "let d = deps($1) in kind('source file', \$d) + buildfiles(\$d)" || return 0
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

# mac_package DIR: before or after the change, DIR holds a Go file that macOS
# builds and Linux doesn't, by its name or its build constraint.
mac_package() {
  local rev status
  for rev in "$BASE_SHA" HEAD; do
    ! git ls-tree --name-only "$rev" "$1/" |
      grep -E '_darwin(_[a-z0-9]+)?(_test)?\.[a-z]+$' >/dev/null || return 0
    status=0
    git grep -qE '^//go:build .*(darwin|cgo|!linux|!\()|^(import|[[:space:]]+)[[:space:]]*"C"' \
      "$rev" -- ":(glob)$1/*.go" || status=$?
    ((status == 1)) || return 0
  done
  return 1
}

# A changed file lies in such a package, or in a folder of one.
mac_code() {
  local path dir
  while IFS= read -r path; do
    dir=$(dirname "$path")
    while [[ $dir != . && ! -f $dir/BUILD.bazel ]]; do
      ! mac_package "$dir" || return 0
      dir=$(dirname "$dir")
    done
    ! mac_package "$dir" || return 0
  done <"$work/changed"
  return 1
}

# signature_rule REV: how the root BUILD.bazel signs afakt. Most changes to that
# file leave this alone, so the whole file doesn't count.
signature_rule() {
  git show "$1:BUILD.bazel" 2>/dev/null | awk -v RS= '/name = "signature_test"/'
}

# The change reaches what signs or packages a Mac program: the files that sign,
# their rules and the programs' BUILD files. A failed query can't rule that out.
mac_signing() {
  local signed='//cmd/afakt-workload:signed + //cmd/afakt-workload:sign.sh' before after
  # A revision without the file has no rule.
  before=$(signature_rule "$BASE_SHA") || true
  after=$(signature_rule HEAD) || true
  [[ $before == "$after" ]] || return 0
  paths "kind('source file', labels(srcs, //:signature_test + $signed)) +
    buildfiles(//cmd/afakt:afakt + $signed)" || return 0
  grep -Fxqf "$work/paths" "$work/changed"
}

# A changed file under rules/ that a build of mac, binary, agents or vz can
# read. Markdown files, docs rules, test data and lint tests can't.
rules_build() {
  local path
  while IFS= read -r path; do
    [[ $path == rules/* ]] || continue
    case $path in
    *.md | rules/docs/* | rules/testdata/* | rules/lint/*/testdata/* | rules/lint/tests/*) ;;
    *) return 0 ;;
    esac
  done <"$work/changed"
  return 1
}

needs() {
  case $1 in
  # The macOS entry of the binary job. A pull request takes a macOS runner only
  # for a change that can behave differently there. A merge group always does.
  mac)
    [[ $GITHUB_EVENT_NAME != pull_request ]] || global ||
      touches '.github/workflows/*' '.github/actions/*' .github/macos-cgo-test.sh \
        .github/hang-watchdog.ps1 '*.bzl' go.mod go.sum ||
      rules_build || mac_code || mac_signing || needs bundle
    ;;
  # The macOS and Windows jobs. A change under rules/ can change how they build.
  binary)
    global || touches '.github/*' 'cmd/*' BUILD.bazel go.mod go.sum || rules_build ||
      feeds '//cmd/afakt + //cmd/afakt:afakt_test + //cmd/afakt-workload:signed +
        //internal/adapter/outbound/secretstore:secretstore_test +
        //internal/adapter/outbound/vmprovider:vmprovider_test +
        //internal/adapter/outbound/hcs:hcs_test + //test/e2e/bundle:bundle_test'
    ;;
  # The bundle test, which only the macOS job can run in full. Its targets are
  # also in the binary check, so that the job starts.
  bundle) global || feeds //test/e2e/bundle:bundle_test ;;
  # What goes into the guest images, and the Linux hypervisor's driver.
  kernel)
    global || touches .github/release/with-btf-tools.sh ||
      feeds '//images/kernel:virtio-amd64_boot_test + //images/vm-base:amd64 +
        //images/vm-base:arm64 + //images/vm-base:hyperv-amd64 +
        //internal/adapter/outbound/cloudhypervisor:all'
    ;;
  # vz.yml's jobs: the guest, the Mac's supervisor and what the workflow runs.
  vz)
    global || touches .github/workflows/vz.yml '.github/release/*' 'images/vm-base/*' \
      go.mod go.sum third_party/zig-downloader.cfg || rules_build ||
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
    global || touches 'images/workload-alpine/*' 'images/base-alpine/*' || rules_build ||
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
