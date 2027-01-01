#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks which jobs choose-jobs.sh picks for a diff of each kind.
set -euo pipefail
script=$PWD/ci/select/choose-jobs.sh
workflow=$PWD/.github/workflows/ci.yml
module=$PWD/MODULE.bazel
scratch=$(mktemp -d "${TEST_TMPDIR:?}/choose.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
export RUNNER_TEMP=$scratch GITHUB_OUTPUT=$scratch/output GITHUB_EVENT_NAME=pull_request
export BASE_SHA=HEAD~1 # Each case is one commit.

# Stand in for Bazel: name the sources of each set of targets. Keep Git real. As a
# function, it doesn't start a program for each query.
bazel() {
  [[ -z ${FAIL_QUERY:-} ]] || return 1
  case "$*" in
  *'labels(srcs,'*)
    echo //images/vm-base:vz.plist
    grep -oE '//cmd/afakt(-server|-worker)?:afakt' <<<"$*" | sed 's/:afakt/:BUILD.bazel/'
    # A file has no sources, so the query has to name the signer itself.
    [[ $* != *'//cmd/afakt-workload:sign.sh + kind('* ]] || echo //cmd/afakt-workload:sign.sh
    [[ $* != *//test/e2e/bundle:bundle_test* ]] || echo //test/e2e/bundle:bundle_test.go
    ;;
  *gitbundle_test*)
    printf '%s\n' //internal/app:{app.go,BUILD.bazel} //internal/adapter/outbound/gitbundle:git.go \
      //internal/adapter/outbound/egress:dialer.go //internal/domain/network:network.go \
      //internal/app/workload:exec_test.go
    if [[ $* == *//internal/adapter/outbound/vendortool:vendortool_test* ]]; then
      printf '%s\n' //internal/adapter/outbound/vendortool:{vendor,tool_test}.go
    fi
    [[ $* != *//internal/adapter/outbound/llmlink:llmlink_test* ]] ||
      echo //internal/adapter/outbound/llmlink:probe.go
    [[ $* != *//internal/adapter/outbound/vmprovider/local:local_test* ]] ||
      echo //internal/adapter/outbound/vmprovider/local:host.go
    [[ $* != *//internal/bootstrap/localworkload:localworkload_test* ]] ||
      echo //internal/bootstrap/localworkload:localworkload_test.go
    if [[ $* == *//internal/adapter/inbound/temporalworker/servertest:servertest_test* ]]; then
      printf '%s\n' //internal/adapter/inbound/temporalworker{:slots,/servertest:agent_test}.go
    fi
    [[ $* != *//internal/adapter/outbound/imagedisk:imagedisk_test* ]] ||
      echo //internal/adapter/outbound/imagedisk:disk_test.go
    [[ $* != *//test/e2e/af:af_test* ]] || echo //internal/app/kb:query.go
    [[ $* != *//pdk/go/osdrivers/...* ]] ||
      printf '%s\n' //pdk/go/osdrivers/files:files{,_windows,_linux}.go
    printf '%s\n' "$*" >"$RUNNER_TEMP/binary-query"
    ;;
  *//cmd/afakt\ +*) printf '%s\n' //internal/app:app.go //internal/app:BUILD.bazel ;;
  *//images/vm-base:amd64*) printf '%s\n' //images/kernel:common.config //images/kernel:amd64.config \
    //images/vm-base:build.sh //internal/guest/hostconn:session.go ;;
  *//images/vm-base:arm64*) printf '%s\n' //images/kernel:common.config //images/kernel:vz-arm64.config \
    //images/vm-base:build.sh //internal/guest/hostconn:session.go ;;
  *//images/base-ubuntu:af_arm64_v8_test*) printf '%s\n' //cmd/af:main.go //images/af:version_test.sh ;;
  *hostile_test*)
    echo //internal/driver/linux/vmsandbox:launcher.go
    [[ $* != *osdrivers/linux/vmsandbox/hostile:hostile_test* ]] ||
      echo //internal/modules/workloads/internal/osdrivers/linux/vmsandbox:launcher.go
    ;;
  *'//internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor/boottest:boottest_test'*)
    printf '%s\n' //internal/driver/linux/vmsandbox:launcher.go \
      //internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor/boottest:images.txt \
      //internal/adapter/outbound/vmimage:{,hyperv/}images.txt \
      //internal/modules/workloads/internal/adapters/vmimage:{,hyperv/}images.txt \
      //internal/modules/workloads/internal/osdrivers/linux/vmsandbox:launcher.go \
      //internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor:driver_linux.go
    if [[ $* == *//test/e2e/workload:workload_test* ]]; then
      printf '%s\n' //test/e2e/workload:workload_test.go //cmd/afakt-workload:main.go
    fi
    ;;
  *) return 1 ;;
  esac
}
# Git stays real, but a case can make it fail to read a file.
git() {
  [[ -z ${FAIL_SHOW:-} || $1 != show ]] || return 1
  command git "$@"
}
export -f bazel git

checks=(binary mac amd64_image arm_image hostile boot agents)
git init -q "$scratch/repo"
cd "$scratch/repo"
git config user.name Test
git config user.email test@example.org
git config commit.gpgsign false
git config maintenance.auto false
mkdir -p internal/app internal/leaf .github/workflows
cat "$workflow" >.github/workflows/ci.yml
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
  [[ $1 != */* ]] || mkdir -p "${1%/*}"
  echo changed >>"$1"
  git add .
  git commit -qm change
  chosen "${@:2}"
}

# One Go package, in the binary and outside it. A job can turn off the setting that
# its settings file has already.
BAZEL_CONFIG='' change internal/app/app.go binary
[[ $(<"$scratch/binary-query") != *--config* ]]
change internal/app/app.go binary
[[ $(<"$scratch/binary-query") == 'query --config=ci --output=label '* ]]
# The query names every test of the job.
tests=$(awk '/^  [a-z-]*:$/ { job = $1 } job == "binary:"' "$workflow" |
  grep -oE '//[a-z/-]+:[a-z_-]+_test')
count=$(wc -l <<<"$tests")
((count > 30))
while IFS= read -r test; do
  grep -Fq -- "$test" "$scratch/binary-query" || { echo "the query lacks $test" >&2 && exit 1; }
done <<<"$tests"
grep -Fq -- '//internal/platform/osdrivers/...' "$scratch/binary-query"
change internal/adapter/outbound/imagedisk/disk_test.go binary
change internal/app/kb/query.go binary
change internal/leaf/leaf.go
# The Mac runs Apple's Git, which the tests of this package meet there.
change internal/adapter/outbound/gitbundle/git.go binary mac
# Each system reports a refused connection in its own way.
change internal/adapter/outbound/egress/dialer.go binary mac
change internal/domain/network/network.go binary mac
change internal/adapter/outbound/llmlink/probe.go binary mac
change internal/adapter/outbound/vmprovider/local/host.go binary mac
# Local workloads refuse to run on Windows, and the tests ask for that sentence there.
change internal/bootstrap/localworkload/localworkload_test.go binary mac
# These tests run real commands and signals, as the tests of localworkload did.
change internal/app/workload/exec_test.go binary mac
# A named worker's tests with a Temporal server ran in the Mac's guest job before.
change internal/adapter/inbound/temporalworker/slots.go binary mac
change internal/adapter/inbound/temporalworker/servertest/agent_test.go binary mac
# One page.
change docs/src/content/docs/page.md
# The guest in the VM images, and the hypervisor's driver.
change internal/guest/hostconn/session.go amd64_image arm_image
change internal/driver/linux/vmsandbox/launcher.go hostile boot
change internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor/boottest/images.txt boot
change test/e2e/workload/workload_test.go boot
change cmd/afakt-workload/main.go binary boot
change internal/adapter/outbound/vmimage/images.txt boot
change internal/adapter/outbound/vmimage/hyperv/images.txt boot
change internal/modules/workloads/internal/adapters/vmimage/images.txt boot
change design/a.tsx
# The af program in the image with the agents.
change cmd/af/main.go binary agents
# A file outside the listed folders picks everything, also one in a folder that is new.
for path in .github/workflows/ci.yml .github/actions/remote-cache/action.yml .bazelrc .gitattributes \
  cmd/afakt/status.sh ci/select/choose-jobs.sh ci/release/macos-sign.sh go.mod files.bzl \
  third_party/rules_go_cover.patch vendor/example.org/mod/mod.go images/vm-base/build.sh \
  rules/go/defs.bzl rules/design/{MODULE.bazel,package.json,pnpm-lock.yaml,pnpm-workspace.yaml} \
  unheard-of/file unheard-of.json; do
  change "$path" "${checks[@]}"
done
# So does each file that a module reads, wherever it is.
modules=$(sed -nE 's|^[^#]*"//([^":]*):([^":]*\.[^":]*)".*|\1/\2|p' "$module" | sort -u)
grep -Fxq docs/package.json <<<"$modules"
while IFS= read -r path; do
  change "${path#/}" "${checks[@]}"
done <<<"$modules"
# No job reads these two.
change .go-arch-lint.yml
change README.md
# A push to main picks everything except the images, which other workflows build there.
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main \
  chosen binary mac hostile boot agents
# A push of another branch chooses by its diff and still picks mac.
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/topic chosen mac

# A deleted file counts for its package.
git rm -q internal/app/old.go
git commit -qm delete
chosen binary

# Go files that only macOS builds, by name or by constraint, and their packages.
change internal/byname/disk_darwin.go mac
change internal/byname/disk_darwin_arm64_test.go mac
change internal/byname/shared.go mac
change internal/byname/testdata/input.txt mac
for constraint in darwin 'darwin && cgo' cgo '!linux'; do
  mkdir -p internal/constraint
  printf '//go:build %s\n' "$constraint" >internal/constraint/vm.go
  git add .
  git commit -qm constraint
  chosen mac
  # The file counts before the change too, when the change deletes it.
  git rm -q internal/constraint/vm.go
  git commit -qm delete
  chosen mac
done
change internal/cgo/keychain.go
printf 'import "C"\n' >>internal/cgo/keychain.go
git commit -qam cgo
chosen mac
# A constraint that Linux meets too doesn't count.
mkdir -p internal/unix
echo '//go:build unix' >internal/unix/files.go
git add .
git commit -qm unix
chosen
# A deleted Mac test.
git rm -q internal/byname/disk_darwin_arm64_test.go
git commit -qm delete
chosen mac
# The Mac's drivers and what every system's drivers share, but not Linux's own.
change internal/driver/macos/programs/programs_darwin.go mac
change internal/driver/files/files.go mac
change internal/support/atomicfile/atomicfile.go mac
change internal/driver/service/service.go mac
change internal/driver/diskspace/diskspace_test.go mac
change internal/adapter/outbound/serverprocess/serverprocess.go mac
# Only macOS checks who signed a vendor's program.
change internal/adapter/outbound/vendortool/vendor.go binary mac
change internal/adapter/outbound/vendortool/tool_test.go binary mac
change internal/adapter/outbound/watchdogrecord/watchdogrecord.go mac
change internal/bootstrap/watchdog/watchdog.go mac
change internal/cmd/afakt-watchdog/afakt-watchdog/writer.go mac
change test/e2e/afakt-watchdog/testdata/check.txt mac
change internal/modules/watchdog/internal/adapters/serverprocess/serverprocess.go mac
change internal/modules/watchdog/internal/adapters/watchdogrecord/watchdogrecord.go mac
change internal/modules/watchdog/internal/cli/afaktwatchdog/afaktwatchdog.go mac
change internal/modules/watchdog/afaktwatchdog/writer.go mac
change test/e2e/afakt-watchdog-next/testdata/check.txt mac
change internal/app/watchdog/watchdog.go
change internal/modules/watchdog/internal/app/watchdog.go
change internal/driver/linux/programs/programs_linux.go
change internal/driver/windows/programs/programs_windows.go
# Below an osdrivers folder, a file's name says if macOS builds it, also in a package
# with a file for macOS. A file that names no system is for all three.
change internal/platform/osdrivers/job/job_darwin.go mac
change pdk/go/osdrivers/files/files.go binary mac
change pdk/go/osdrivers/files/files_windows.go binary
change pdk/go/osdrivers/files/files_linux.go binary
for file in job.go job_unix.go job_unix_test.go testdata/input.txt; do
  change "internal/platform/osdrivers/job/$file" mac
done
for file in job_linux.go job_linux_test.go job_windows.go job_windows_test.go; do
  change "internal/platform/osdrivers/job/$file"
done
change internal/modules/area/internal/adapters/name/osdrivers/name_unix.go mac
# A folder for one system decides for every file in it, also a BUILD file.
drivers=internal/modules/workloads/internal/osdrivers
change "$drivers/hypervisor/hypervisor.go" mac
change "$drivers/macos/vz/BUILD.bazel" mac
change "$drivers/linux/other/BUILD.bazel"
change "$drivers/windows/hcs/BUILD.bazel"
change "$drivers/hypervisor/linux/BUILD.bazel"
# The module's Linux drivers pick the jobs that the old ones do.
change "$drivers/linux/vmsandbox/launcher.go" hostile boot
change "$drivers/linux/cloudhypervisor/driver_linux.go" boot
# What signs a Mac program, and the workflows.
change cmd/afakt/BUILD.bazel binary mac
change cmd/afakt-server/BUILD.bazel binary mac
change cmd/afakt-worker/BUILD.bazel binary mac
change cmd/afakt-workload/sign.sh binary mac
change test/e2e/bundle/bundle_test.go mac
# Under rules/, docs, docs and design rules, the agent use test and lint test data don't count.
change rules/README.md
change rules/docs/README.md
change rules/docs/schemas/frontmatter.schema.json
change rules/lint/tests/okf_docs/testdata/tree/docs/schemas/frontmatter.schema.json
change rules/design/defs.bzl
change rules/design/layout.mjs
change rules/agent_use/run.py
change design/project.bzl
# They don't hide what another file in the same change picks.
echo changed >>rules/design/defs.bzl
change cmd/linked.bzl binary mac
change .github/workflows/previews-deploy.yml binary mac
# A merge group applies the same macOS selection as a pull request.
GITHUB_EVENT_NAME=merge_group change docs/src/content/docs/other.md
GITHUB_EVENT_NAME=merge_group change internal/app/app.go binary
GITHUB_EVENT_NAME=merge_group change images/vm-base/build.sh "${checks[@]}"
GITHUB_EVENT_NAME=merge_group change internal/byname/shared.go mac
# The word list and Vale files pick nothing on their own, except .bzl files below .vale/.
change .cspell-words.txt
GITHUB_EVENT_NAME=merge_group chosen
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main \
  chosen binary mac hostile boot agents
change .vale/project/WordList.yml
change .vale/packages.bzl "${checks[@]}"
change .vale/sub/rule.bzl "${checks[@]}"
# Together with a Go file for macOS, the word list picks what that file picks alone.
echo changed >>.cspell-words.txt
change internal/byname/disk_darwin.go mac

# Without the job in the workflow, the script can't rule it out.
sed -i 's/^  binary:$/  programs:/' .github/workflows/ci.yml
git commit -qam rename
change internal/leaf/leaf.go binary
cat "$workflow" >.github/workflows/ci.yml
git commit -qam restore
# A failed query or a missing base runs everything that it can't rule out.
change internal/leaf/leaf.go
FAIL_QUERY=1 chosen binary mac amd64_image arm_image hostile boot agents
BASE_SHA=missing chosen "${checks[@]}" 2>/dev/null

# edit SCRIPT CHECK...: this sed script for ci.yml picks these checks. It edits the
# lines after the first Bazel test of the job binary, which starts a list of targets.
list='/^  binary:$/,$ { /^          bazel test --config=ci$/'
edit() {
  sed -i "$1" .github/workflows/ci.yml
  git diff --quiet -- .github/workflows/ci.yml && { echo "no edit: $1" >&2 && exit 1; }
  git commit -qam edit
  chosen "${@:2}"
}
# add LINE CHECK...: a new line in that list picks these checks.
add() {
  edit "$list a\\          $1
}" "${@:2}"
}
# Every check but mac, as another change of ci.yml picks in a merge group.
others=(binary amd64_image arm_image hostile boot agents)
add '//internal/new:new_test' "${others[@]}"
edit '/^          \/\/internal\/new:new_test$/d' "${others[@]}"
add '//internal/new/... //internal/other:other_test' "${others[@]}"
windows="\${{ runner.os == 'Windows' \&\& '//internal/new:windows_test' || '' }}"
add "$windows" "${others[@]}"
add "${windows/Windows/macOS}" "${checks[@]}"
# Every other line picks mac, also beside a test target.
add '# A comment.' "${checks[@]}"
add '//internal/new:new' "${checks[@]}"
add '-//internal/new:new_test' "${checks[@]}"
edit "$list"' { a\          //internal/beside:beside_test
}; }; s/^      - name: Set up cosign$/& again/' "${checks[@]}"
# So does a test target in another job.
edit '/^  checks:$/a\          //internal/elsewhere:elsewhere_test' "${checks[@]}"
# A new package with its test in the list.
mkdir -p internal/new
touch internal/new/BUILD.bazel internal/new/new.go internal/new/new_test.go
git add internal/new
add '//internal/new:new_test' "${others[@]}"
# Another workflow, without ci.yml and with it.
echo changed >.github/workflows/other.yml
git add .github/workflows/other.yml
git commit -qm workflow
chosen binary mac
echo changed >>.github/workflows/other.yml
git add .github/workflows/other.yml
add '//internal/workflow:workflow_test' "${checks[@]}"
# A push to main still picks everything, and so does a failed Git call.
add '//internal/pushed:pushed_test' "${others[@]}"
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main \
  chosen binary mac hostile boot agents
FAIL_SHOW=1 chosen "${checks[@]}"
# A test that moves from the Linux list to the one for macOS and Windows picks mac.
moved='//internal/new:moved_test'
move="\\|^          $moved\$|d; /^          --flaky_test_attempts=1\$/a\\          $moved"
add "$moved" "${others[@]}"
GITHUB_EVENT_NAME=merge_group edit "$move" "${checks[@]}"
# So does one that becomes Windows's alone in its list.
edit "s#^          $moved\$#          ${windows/new:windows_test/new:moved_test}#" "${checks[@]}"

# A pull request leaves these jobs to its merge group, unless it changes files of their
# own. That needs no query.
checks=(binary mac arm_image agents)
export OWN_FILES_ONLY=true FAIL_QUERY=1
change internal/app/app.go
change internal/guest/hostconn/session.go
change internal/driver/files/files.go
change cmd/af/main.go
change go.mod
change internal/platform/osdrivers/job/job_linux.go
change internal/platform/osdrivers/job/job_linux_test.go
change internal/platform/osdrivers/job/job_windows.go binary
change internal/platform/osdrivers/job/job_windows_test.go binary
change internal/platform/osdrivers/job/job_darwin.go binary mac
change internal/platform/osdrivers/job/job_unix.go binary mac
change internal/platform/osdrivers/job/job_unix_test.go binary mac
change internal/platform/osdrivers/job/job.go binary mac
change "$drivers/windows/hcs/BUILD.bazel" binary
change "$drivers/linux/other/BUILD.bazel"
change "$drivers/macos/vz/BUILD.bazel" binary mac
change internal/driver/windows/programs/programs_windows.go binary
change internal/byname/disk_windows_test.go binary
change internal/driver/macos/programs/programs_darwin.go binary mac
change internal/byname/disk_darwin_arm64_test.go binary mac
change ci/release/macos-sign.sh binary mac
change images/vm-base/build.sh arm_image
change images/kernel/hyperv-amd64.config arm_image
change images/base-alpine/BUILD.bazel agents
change images/workload-agents/BUILD.bazel agents
change .github/workflows/ci.yml "${checks[@]}"
change ci/select/choose-jobs.sh "${checks[@]}"
# A pull request leaves mac out for test targets in ci.yml too.
cat "$workflow" >.github/workflows/ci.yml
git commit -qam restore
add '//internal/new:new_test' binary arm_image agents
edit '/^          \/\/internal\/new:new_test$/d' binary arm_image agents
add "$windows" binary arm_image agents
add "${windows/Windows/macOS}" "${checks[@]}"
add '# A comment.' "${checks[@]}"
echo changed >>.github/workflows/other.yml
git add .github/workflows/other.yml
add '//internal/workflow:workflow_test' "${checks[@]}"
add "$moved" binary arm_image agents
edit "$move" "${checks[@]}"
# Its own Mac files still count.
echo changed >>internal/byname/shared_darwin.go
git add internal/byname/shared_darwin.go
add '//internal/byname:byname_test' binary mac arm_image agents
BASE_SHA=missing chosen "${checks[@]}" 2>/dev/null
echo 'choose-jobs: every choice matched'
