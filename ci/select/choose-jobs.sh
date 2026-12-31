#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: choose-jobs.sh CHECK...
# Chooses which of the named CI checks the change from BASE_SHA to HEAD needs,
# and writes CHECK=true or CHECK=false to GITHUB_OUTPUT. A push to main needs
# every check except the images', which vz.yml and base-images.yml build there. So
# does a change that the script can't read, and one outside the folders that
# `unlisted` names. The check `mac` is narrow on pull requests and merge groups, and
# new or removed test targets in ci.yml don't count for it. Moved ones do.
# BAZEL_CONFIG names the setting for its queries, `ci` by default. A job whose
# settings file already turns that on passes an empty value.
# With OWN_FILES_ONLY=true, a check is chosen only for a change to files of its own, and
# without Bazel. Pull requests do that, and their merge groups choose in full.
set -euo pipefail

work=$(mktemp -d "${RUNNER_TEMP:?}/choose.XXXXXXXX")
all=false main=false config=${BAZEL_CONFIG-ci}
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

# A changed file below an osdrivers folder is tested on macOS. Its folder or its name says
# which systems build it, and a file that names none is for all three (RFC 0018, "Choosing the CI
# runners"). Every change is tested on Linux.
osdrivers_on_mac() {
  local path
  while IFS= read -r path; do
    case $path in
    */osdrivers/linux/* | */osdrivers/*/linux/*) ;;
    */osdrivers/windows/* | */osdrivers/*/windows/*) ;;
    */osdrivers/*_linux.go | */osdrivers/*_linux_test.go) ;;
    */osdrivers/*_windows.go | */osdrivers/*_windows_test.go) ;;
    */osdrivers/*) return 0 ;;
    esac
  done <"$work/changed"
  return 1
}

# A changed file that isn't in this list needs every job. The jobs read the listed files
# only through a Bazel target, so feeds finds them, or not at all. Other files change a
# build without a target that names them, such as a patch in third_party/ or a script in ci/.
# A folder that's missing here costs time, and doesn't hide a failure.
unlisted() {
  local path
  while IFS= read -r path; do
    case $path in
    # The jobs' own workflow, the script that Bazel runs for each build, and what the
    # module files read.
    .github/workflows/ci.yml | cmd/afakt/status.sh | *MODULE.bazel | */package.json | */pnpm-*.yaml)
      return 0
      ;;
    internal/* | cmd/* | docs/* | test/* | design/* | .github/workflows/*) ;;
    # The jobs don't run the tests of the rules.
    rules/*.md | rules/docs/* | rules/testdata/* | rules/lint/*/testdata/* | rules/lint/tests/*) ;;
    # Only design/ loads these, and no job builds anything there.
    rules/design/* | rules/agent_use/*) ;;
    # The root BUILD.bazel loads .vale/packages.bzl, so a .bzl file below .vale/ can break every build.
    .vale/*.bzl) return 0 ;;
    # Only the prose and spelling checks read these, and those don't depend on this script.
    .cspell-words.txt | .vale/*) ;;
    .go-arch-lint.yml) ;;
    */*) return 0 ;;
    *.md) ;;
    *) return 0 ;;
    esac
  done <"$work/changed"
  return 1
}

label='//[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*(:[A-Za-z0-9_.-]+_test|/[.]{3})'
windows="[$][{][{] runner[.]os == 'Windows' && '$label' [|][|] '' [}][}]"
target_line="^ *($label( +$label)*|$windows) *\$"

# without_targets REV FILE: ci.yml there, without the test target lines of the job binary.
# FILE gets each of their labels with its place: the number of other lines above it, and
# whether it's for Windows alone.
without_targets() {
  local line rest only place=0 job=
  git show "$1:.github/workflows/ci.yml" >"$work/ci" || return 1
  while IFS= read -r line; do
    # A line that starts at the left edge or two spaces in starts another job or key.
    [[ $line != [!\ \#]* && $line != '  '[!\ \#]* ]] || job=$line
    if [[ $job == '  binary:' && $line =~ $target_line ]]; then
      rest=$line only=
      [[ $line != *runner.os* ]] || only=windows
      while [[ $rest =~ $label ]]; do
        echo "${BASH_REMATCH[0]} $place $only" >&3
        rest=${rest#*"${BASH_REMATCH[0]}"}
      done
    else
      place=$((place + 1))
      printf '%s\n' "$line"
    fi
  done <"$work/ci" 3>"$2" && sort -o "$2" "$2"
}

# ci.yml is the only workflow that changed, and only in test targets of the job
# binary, none of them moved: no label is both removed and added. main runs those on
# macOS after the merge.
only_test_targets() {
  local workflows
  workflows=$(grep '^\.github/workflows/' "$work/changed") || return 1
  [[ $workflows == .github/workflows/ci.yml ]] &&
    without_targets "$BASE_SHA" "$work/old" >"$work/before" &&
    without_targets HEAD "$work/new" >"$work/after" &&
    cmp -s "$work/before" "$work/after" &&
    comm -23 "$work/old" "$work/new" | cut -d' ' -f1 | sort -u >"$work/removed" &&
    comm -13 "$work/old" "$work/new" | cut -d' ' -f1 | sort -u >"$work/added" &&
    comm -12 "$work/removed" "$work/added" >"$work/moved" &&
    [[ ! -s $work/moved ]]
}

# paths QUERY: writes the files that the query names to $work/paths.
paths() {
  bazel query ${config:+"--config=$config"} --output=label "$1" >"$work/sources" &&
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

# job_targets JOB: every target that the job's steps in ci.yml name, for a query. A
# list of its own here would miss the tests that someone adds there. Without the job,
# the query fails, so the job runs.
job_targets() {
  sed -n "/^  $1:\$/,/^  [a-z-]*:\$/p" .github/workflows/ci.yml |
    grep -oE "(^|[ '])//[a-z][^ '\"]*" | tr -d " '" | sort -u | paste -sd+ -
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

# A changed file lies in such a package, or in a folder of one. Below an osdrivers
# folder, the file's own name decides instead.
mac_code() {
  local path dir
  while IFS= read -r path; do
    [[ $path != */osdrivers/* ]] || continue
    dir=$(dirname "$path")
    while [[ $dir != . && ! -f $dir/BUILD.bazel ]]; do
      ! mac_package "$dir" || return 0
      dir=$(dirname "$dir")
    done
    ! mac_package "$dir" || return 0
  done <"$work/changed"
  return 1
}

# A build rule changed that macOS can load: any but those of the design system.
mac_rules() {
  grep '\.bzl$' "$work/changed" | grep -vE '^(rules/)?design/' >/dev/null
}

# A driver changed that macOS builds: any but those of Linux and Windows.
mac_driver() {
  grep '^internal/driver/' "$work/changed" |
    grep -vE '^internal/driver/(linux|windows)/' >/dev/null
}

# The change reaches what signs or packages a Mac program, or the test of that: the
# files that sign, their rules and the programs' BUILD files. A failed query can't rule
# that out.
mac_signing() {
  local signed='//cmd/afakt-workload:signed + //test/e2e/bundle:bundle_test'
  local signer=//cmd/afakt-workload:sign.sh # A file, so it has no sources to ask for.
  paths "$signer + kind('source file', labels(srcs, //ci/release:signature_test + $signed)) +
    buildfiles(//cmd/afakt:afakt + //cmd/afakt-server:afakt-server +
    //cmd/afakt-worker:afakt-worker + $signer + $signed)" || return 0
  grep -Fxqf "$work/paths" "$work/changed"
}

needs() {
  case $1 in
  # The macOS entry of the binary job. Pull requests and merge groups take a
  # macOS runner only for a change that can behave differently there.
  mac)
    [[ $GITHUB_EVENT_NAME != pull_request && $GITHUB_EVENT_NAME != merge_group ]] ||
      touches '.github/workflows/*' \
        'internal/support/atomicfile/*' 'internal/support/capture/*' ||
      touches 'internal/adapter/outbound/gitbundle/*' 'internal/adapter/outbound/egress/*' \
        'internal/adapter/outbound/serverprocess/*' 'internal/adapter/outbound/watchdogrecord/*' \
        'internal/adapter/outbound/vendortool/*' 'internal/bootstrap/watchdog/*' \
        'internal/modules/secrets/internal/adapters/vendortool/*' \
        'internal/adapter/outbound/llmlink/*' 'internal/adapter/outbound/vmprovider/local/*' \
        'internal/cmd/afakt-watchdog/*' 'test/e2e/afakt-watchdog/*' 'internal/domain/network/*' \
        'internal/modules/watchdog/internal/adapters/serverprocess/*' \
        'internal/modules/watchdog/internal/adapters/watchdogrecord/*' \
        'internal/modules/watchdog/internal/cli/afaktwatchdog/*' \
        'internal/modules/watchdog/afaktwatchdog/*' 'test/e2e/afakt-watchdog-next/*' \
        'internal/app/workload/*' 'internal/adapter/inbound/temporalworker/*' \
        'internal/bootstrap/localworkload/*' ||
      mac_rules || mac_driver || osdrivers_on_mac || mac_code || mac_signing
    ;;
  # The macOS and Windows jobs. No job of another system builds Linux's drivers for
  # their own sake.
  binary)
    touches '.github/workflows/*' 'cmd/*' ||
      feeds "$(job_targets binary || true) - //internal/driver/linux/... -
        //internal/modules/workloads/internal/osdrivers/linux/..."
    ;;
  # What goes into one guest image.
  amd64_image) feeds //images/vm-base:amd64 ;;
  arm_image) feeds //images/vm-base:arm64 ;;
  hostile)
    feeds '//internal/driver/linux/vmsandbox/hostile:hostile_test +
      //internal/modules/workloads/internal/osdrivers/linux/vmsandbox/hostile:hostile_test'
    ;;
  # The Linux guest boot and local workload tests. None of them runs the module's
  # drivers yet, but a change to one picks what a change to the old one does.
  boot)
    feeds '//internal/adapter/outbound/cloudhypervisor/boottest:boottest_test +
      //test/e2e/workload:workload_test +
      //internal/modules/workloads/internal/osdrivers/hypervisor/host'
    ;;
  # The tests of the image with the coding agents. The query names its af layers
  # alone, because a query of the image itself would download the agents.
  # The same job tests the arm64 workload bases.
  agents)
    feeds '//cmd/af:layer_amd64 + //cmd/af:layer_arm64_v8 +
      //images/base-alpine:af_arm64_v8_test + //images/base-alpine:user_arm64_v8_test +
      //images/base-ubuntu:af_arm64_v8_test +
      //internal/modules/workloads/internal/osdrivers/linux/proxysandbox:proxysandbox_test'
    ;;
  *)
    echo "choose-jobs: unknown check $1" >&2
    exit 2
    ;;
  esac
}

# own CHECK: a changed path shows that the file belongs to this check's system or image.
own() {
  case $1 in
  mac)
    touches 'internal/driver/macos/*' '*_darwin.*' '*_darwin_*' 'ci/release/macos-*' ||
      osdrivers_on_mac
    ;;
  binary)
    own mac || touches 'internal/driver/windows/*' '*/osdrivers/windows/*' \
      '*_windows.*' '*_windows_*'
    ;;
  arm_image) touches 'images/kernel/*' 'images/vm-base/*' ;;
  # The arm64 runner of this job also tries the workload proxy's sandbox.
  agents)
    touches 'images/workload-agents/*' 'images/base-*' \
      'internal/modules/workloads/internal/osdrivers/linux/proxysandbox/*'
    ;;
  *)
    echo "choose-jobs: $1 has no files of its own" >&2
    exit 2
    ;;
  esac
}

# chooses CHECK: the files in $work/changed need it.
chooses() {
  if [[ ${OWN_FILES_ONLY:-} == true ]]; then
    touches .github/workflows/ci.yml ci/select/choose-jobs.sh || own "$1"
  else
    unlisted || needs "$1"
  fi
}

for check; do
  value=false
  if [[ $main == true && $check == *_image ]]; then
    : # Another workflow builds the image.
  elif [[ $all == true ]]; then
    value=true
  elif [[ $check == mac ]] && only_test_targets; then
    # ci.yml alone doesn't pick mac then, so the other files decide.
    mkdir -p "$work/mac"
    grep -vFx .github/workflows/ci.yml "$work/changed" >"$work/mac/changed" || true
    ! (work=$work/mac && chooses mac) || value=true
  elif chooses "$check"; then
    value=true
  fi
  echo "$check=$value"
done | tee -a "${GITHUB_OUTPUT:?}"
