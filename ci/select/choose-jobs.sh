#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: choose-jobs.sh CHECK...
# Chooses which of the named CI checks the change from BASE_SHA to HEAD needs,
# and writes CHECK=true or CHECK=false to GITHUB_OUTPUT. A push to main needs
# every check except the images', which vz.yml and base-images.yml build there. A
# change to the workflow or to this script needs every check, and so does a
# change that the script can't read. The check `mac` is narrow on pull requests
# and merge groups. The check `split_lint` takes none of those shortcuts: it's
# true only on those two events, for a change that it can read and that lints
# every package again.
set -euo pipefail

work=$(mktemp -d "${RUNNER_TEMP:?}/choose.XXXXXXXX")
all=false main=false
[[ ${GITHUB_EVENT_NAME:?} != push || ${GITHUB_REF:?} != refs/heads/main ]] || main=true
if [[ $main == true ]] ||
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
  local rev status=0
  for rev in "$BASE_SHA" HEAD; do
    ! git ls-tree --name-only "$rev" "$1/" |
      grep -E '_darwin(_[a-z0-9]+)?(_test)?\.[a-z]+$' >/dev/null || return 0
  done
  git grep -qE '^//go:build .*(darwin|cgo|!linux|!\()|^(import|[[:space:]]+)[[:space:]]*"C"' \
    "$BASE_SHA" HEAD -- ":(glob)$1/*.go" || status=$?
  ((status != 1))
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

# A driver changed that macOS builds: any but those of Linux and Windows.
mac_driver() {
  grep '^internal/driver/' "$work/changed" |
    grep -vE '^internal/driver/(linux|windows)/' >/dev/null
}

# signature_rule REV: how ci/release/BUILD.bazel signs afakt. Most changes to that
# file leave this alone, so the whole file doesn't count.
signature_rule() {
  git show "$1:ci/release/BUILD.bazel" 2>/dev/null | awk -v RS= '/name = "signature_test"/'
}

# The change reaches what signs or packages a Mac program: the files that sign,
# their rules and the programs' BUILD files. A failed query can't rule that out.
mac_signing() {
  local signed='//cmd/afakt-workload:signed + //cmd/afakt-workload:sign.sh' before after
  # A revision without the file has no rule.
  before=$(signature_rule "$BASE_SHA") || true
  after=$(signature_rule HEAD) || true
  [[ $before == "$after" ]] || return 0
  paths "kind('source file', labels(srcs, //ci/release:signature_test + $signed)) +
    buildfiles(//cmd/afakt:afakt + //cmd/afakt-server:afakt-server +
    //cmd/afakt-worker:afakt-worker + $signed)" || return 0
  grep -Fxqf "$work/paths" "$work/changed"
}

# A changed file under rules/ that a build of mac, binary or agents can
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

# linter_archive REV: the Linux amd64 golangci-lint pin, without the other
# tools in its file.
linter_archive() {
  git show "$1:rules/go/private/tools.bzl" 2>/dev/null |
    awk -v RS= '/name = "afakt_rules_golangci_lint_linux_x86_64",/'
}

# split_lint: the diff changes what every lint report reads, so CI shares the
# lint among four runners.
split_lint() {
  [[ $GITHUB_EVENT_NAME == pull_request || $GITHUB_EVENT_NAME == merge_group ]] || return 1
  ! touches .golangci.yml lint.bzl rules/go/private/golangci_lint.{bzl,sh} \
    rules/go/private/{driver,report}/main.go || return 0
  touches rules/go/private/tools.bzl || return 1
  local before after
  # A revision without the file has no pin.
  before=$(linter_archive "$BASE_SHA") || true
  after=$(linter_archive HEAD) || true
  [[ $before != "$after" ]]
}

needs() {
  case $1 in
  # The macOS entry of the binary job. Pull requests and merge groups take a
  # macOS runner only for a change that can behave differently there.
  mac)
    [[ $GITHUB_EVENT_NAME != pull_request && $GITHUB_EVENT_NAME != merge_group ]] || global ||
      touches '.github/workflows/*' '.github/actions/*' \
        'ci/release/macos-sign*' ci/run/fetch-retry.{ps1,sh} \
        ci/run/hang-watchdog.ps1 ci/run/keep-crash.sh '*.bzl' go.mod go.sum \
        'internal/support/atomicfile/*' 'internal/support/capture/*' ||
      touches 'internal/adapter/outbound/gitbundle/*' 'internal/adapter/outbound/egress/*' \
        'internal/adapter/outbound/serverprocess/*' 'internal/adapter/outbound/watchdogrecord/*' \
        'internal/adapter/outbound/vendortool/*' 'internal/bootstrap/watchdog/*' \
        'internal/adapter/outbound/llmlink/*' 'internal/adapter/outbound/vmprovider/local/*' \
        'internal/cmd/afakt-watchdog/*' 'test/e2e/afakt-watchdog/*' 'internal/domain/network/*' \
        'internal/app/workload/*' 'internal/adapter/inbound/temporalworker/*' \
        'internal/bootstrap/localworkload/*' ||
      rules_build || mac_driver || mac_code || mac_signing
    ;;
  # The macOS and Windows jobs. A change under rules/ can change how they build.
  binary)
    global || touches '.github/*' 'ci/*' 'cmd/*' BUILD.bazel go.mod go.sum || rules_build ||
      feeds '//internal/driver/... - //internal/driver/linux/... +
        //cmd/afakt + //cmd/afakt-server + //cmd/afakt-worker + //test/e2e/afakt:afakt_test +
        //cmd/afakt-workload:signed +
        //internal/adapter/inbound/temporalworker/servertest:servertest_test +
        //internal/adapter/outbound/secretstore:secretstore_test +
        //internal/adapter/outbound/gitbundle:gitbundle_test +
        //internal/adapter/outbound/llmlink:llmlink_test +
        //internal/adapter/outbound/egress:egress_test + //internal/domain/network:network_test +
        //internal/adapter/outbound/vendortool:vendortool_test +
        //internal/adapter/outbound/vmprovider:vmprovider_test +
        //internal/adapter/outbound/vmprovider/local:local_test +
        //internal/adapter/outbound/terminaltool:terminaltool_test +
        //internal/app/workload:workload_test +
        //internal/bootstrap/localworkload:localworkload_test +
        //internal/adapter/outbound/installation:installation_test +
        //internal/support/cliprompt:cliprompt_test +
        //internal/app/watchdog:watchdog_test +
        //internal/bootstrap/watchdog:watchdog_test +
        //internal/cmd/afakt-watchdog/afakt-watchdog:afakt-watchdog_test +
        //test/e2e/afakt-watchdog:afakt-watchdog_test'
    ;;
  # What goes into the x86 guest images, and the Linux hypervisor's driver.
  kernel)
    global || touches ci/release/with-btf-tools.sh ||
      feeds '//images/kernel:virtio-amd64_boot_test + //images/vm-base:amd64 +
        //images/vm-base:hyperv-amd64 + //internal/driver/linux/cloudhypervisor:all'
    ;;
  # What goes into one guest image.
  amd64_image) global || touches ci/release/with-btf-tools.sh || feeds //images/vm-base:amd64 ;;
  arm_image) global || touches ci/release/with-btf-tools.sh || feeds //images/vm-base:arm64 ;;
  hostile) global || feeds //internal/driver/linux/vmsandbox/hostile:hostile_test ;;
  # The Linux guest boot and local workload tests.
  boot)
    global || feeds '//internal/adapter/outbound/cloudhypervisor/boottest:boottest_test +
      //test/e2e/workload:workload_test'
    ;;
  # The tests of the image with the coding agents. The query names its af layers
  # alone, because a query of the image itself would download the agents.
  # The same job tests the arm64 workload bases.
  agents)
    global || touches 'images/workload-agents/*' 'images/base-alpine/*' || rules_build ||
      feeds '//cmd/af:layer_amd64 + //cmd/af:layer_arm64_v8 +
        //images/base-alpine:af_arm64_v8_test + //images/base-alpine:user_arm64_v8_test +
        //images/base-ubuntu:af_arm64_v8_test'
    ;;
  vendor)
    touches go.mod go.sum 'vendor/*' third_party/vendor.sh third_party/analyzers.go rules/go/go.mod
    ;;
  gazelle)
    touches '*.go' '*.proto' '*BUILD' '*BUILD.bazel' '*.bzl' go.mod go.sum rules/go/go.mod \
      rules/go/go.sum '*MODULE.bazel*'
    ;;
  gazelle_js)
    touches '*.[cm][jt]s' '*.[jt]s' '*.[jt]sx' '*package.json' '*pnpm-lock.yaml' '*tsconfig*.json' \
      '*BUILD' '*BUILD.bazel' '*.bzl' '*MODULE.bazel*'
    ;;
  # The signatures of the VM images that the two images.txt pin, and their check.
  vm_pins)
    touches internal/adapter/outbound/vmimage/images.txt \
      internal/adapter/outbound/vmimage/hyperv/images.txt ci/release/vm-images.sh
    ;;
  *)
    echo "choose-jobs: unknown check $1" >&2
    exit 2
    ;;
  esac
}

! touches .github/workflows/ci.yml ci/select/choose-jobs.sh || all=true
for check; do
  value=false
  if [[ $check == split_lint ]]; then
    ! split_lint || value=true
  elif [[ $main == true && $check == *_image ]]; then
    : # Another workflow builds the image.
  elif [[ $all == true ]] || needs "$check"; then
    value=true
  fi
  echo "$check=$value"
done | tee -a "${GITHUB_OUTPUT:?}"
