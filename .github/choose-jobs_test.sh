#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks which jobs choose-jobs.sh picks for a diff of each kind.
set -euo pipefail
script=$PWD/.github/choose-jobs.sh
scratch=$(mktemp -d "${TEST_TMPDIR:?}/choose.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
export RUNNER_TEMP=$scratch GITHUB_OUTPUT=$scratch/output GITHUB_EVENT_NAME=pull_request
export PATH="$scratch:$PATH" BASE_SHA

# Stand in for Bazel: name the sources of each set of targets. Keep Git real.
cat >"$scratch/bazel" <<'MOCK'
#!/usr/bin/env bash
[[ -z ${FAIL_QUERY:-} ]] || exit 1
case "$*" in
*signature_test*)
  echo //images/vm-base:vz.plist
  grep -oE '//cmd/afakt(-server|-worker)?:afakt' <<<"$*" | sed 's/:afakt/:BUILD.bazel/'
  ;;
*gitbundle_test*) printf '%s\n' //internal/app:{app.go,BUILD.bazel} //internal/adapter/outbound/gitbundle:git.go ;;
*//cmd/afakt\ +*) printf '%s\n' //internal/app:app.go //internal/app:BUILD.bazel ;;
*//images/kernel:*) printf '%s\n' //images/kernel:common.config //images/kernel:amd64.config \
  //images/vm-base:build.sh //internal/guest/hostconn:session.go \
  //internal/driver/linux/cloudhypervisor:{vm,vm_test}.go ;;
*//images/vm-base:amd64*) printf '%s\n' //images/kernel:common.config //images/kernel:amd64.config \
  //images/vm-base:build.sh //internal/guest/hostconn:session.go ;;
*//images/vm-base:arm64*) printf '%s\n' //images/kernel:common.config //images/kernel:vz-arm64.config \
  //images/vm-base:build.sh //internal/guest/hostconn:session.go ;;
*//images/base-ubuntu:af_arm64_v8_test*) printf '%s\n' //cmd/af:main.go //images/af:version_test.sh ;;
*hostile_test*) echo //internal/driver/linux/vmsandbox:launcher.go ;;
*boottest_test*) printf '%s\n' //internal/driver/linux/vmsandbox:launcher.go \
  //internal/adapter/outbound/cloudhypervisor/boottest:images.txt \
  //internal/adapter/outbound/vmimage:{,hyperv/}images.txt ;;
*) exit 1 ;;
esac
MOCK
chmod +x "$scratch/bazel"

checks=(binary mac kernel amd64_image arm_image hostile boot agents vendor gazelle gazelle_js
  vm_pins)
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
# The Mac runs Apple's Git, which the tests of this package meet there.
change internal/adapter/outbound/gitbundle/git.go binary mac gazelle
# One page.
change docs/src/content/docs/page.md
change go.mod binary mac vendor gazelle
change vendor/example.org/mod/mod.go vendor gazelle
# The VM image, the guest in it, the kernel's two builds and the hypervisor's driver.
change images/vm-base/build.sh kernel amd64_image arm_image
change internal/guest/hostconn/session.go kernel amd64_image arm_image gazelle
change images/kernel/common.config kernel amd64_image arm_image
change images/kernel/amd64.config kernel amd64_image
change images/kernel/vz-arm64.config arm_image
change .github/release/with-btf-tools.sh binary kernel amd64_image arm_image
# The host's code boots the kernel, but it isn't in the image.
change internal/driver/linux/cloudhypervisor/vm.go kernel gazelle
change internal/driver/linux/cloudhypervisor/vm_test.go kernel gazelle
# A test beside the image that isn't in it.
change images/vm-base/containerd_osv_test.go gazelle
change internal/driver/linux/vmsandbox/launcher.go hostile boot gazelle
change internal/adapter/outbound/cloudhypervisor/boottest/images.txt boot
change internal/adapter/outbound/vmimage/images.txt boot vm_pins
change internal/adapter/outbound/vmimage/hyperv/images.txt boot vm_pins
change .github/release/vm-images.sh binary vm_pins
change MODULE.bazel binary mac kernel amd64_image arm_image hostile boot agents gazelle gazelle_js
change design/a.tsx gazelle_js
change .github/release/prune.py binary
# The image with the agents, the bases that its job tests, and their af program.
change images/workload-agents/version_test.sh agents
change images/base-alpine/rootfs.sh agents
change images/af/version_test.sh agents
change cmd/af/main.go binary agents gazelle
# The workflow itself picks everything. So does a push to main, except the images,
# which other workflows build there.
change .github/workflows/ci.yml "${checks[@]}"
change README.md
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main \
  chosen binary mac kernel hostile boot agents vendor gazelle gazelle_js vm_pins
# A push of another branch chooses by its diff and still picks mac.
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/topic chosen mac

# A deleted file counts for its package.
BASE_SHA=$(git rev-parse HEAD)
git rm -q internal/app/old.go
git commit -qm delete
chosen binary gazelle

# Go files that only macOS builds, by name or by constraint, and their packages.
change internal/byname/disk_darwin.go mac gazelle
change internal/byname/disk_darwin_arm64_test.go mac gazelle
change internal/byname/shared.go mac gazelle
change internal/byname/testdata/input.txt mac
for constraint in darwin 'darwin && cgo' cgo '!linux'; do
  BASE_SHA=$(git rev-parse HEAD)
  mkdir -p internal/constraint
  printf '//go:build %s\n' "$constraint" >internal/constraint/vm.go
  git add .
  git commit -qm constraint
  chosen mac gazelle
  # The file counts before the change too, when the change deletes it.
  BASE_SHA=$(git rev-parse HEAD)
  git rm -q internal/constraint/vm.go
  git commit -qm delete
  chosen mac gazelle
done
change internal/cgo/keychain.go gazelle
BASE_SHA=$(git rev-parse HEAD)
printf 'import "C"\n' >>internal/cgo/keychain.go
git commit -qam cgo
chosen mac gazelle
# A constraint that Linux meets too doesn't count.
BASE_SHA=$(git rev-parse HEAD)
mkdir -p internal/unix
echo '//go:build unix' >internal/unix/files.go
git add .
git commit -qm unix
chosen gazelle
# A deleted Mac test.
BASE_SHA=$(git rev-parse HEAD)
git rm -q internal/byname/disk_darwin_arm64_test.go
git commit -qm delete
chosen mac gazelle
# The Mac's drivers and what every system's drivers share, but not Linux's own.
change internal/driver/macos/files/files_darwin.go mac gazelle
change internal/driver/files/files.go mac gazelle
change internal/driver/service/service.go mac gazelle
change internal/driver/linux/files/files_linux.go gazelle
# What signs a Mac program, the rules and the workflows.
change images/vm-base/vz.plist mac
change .github/release/macos-sign.sh binary mac
change .github/release/macos-sign_test.sh binary mac
change .github/release/bundle.py binary
change cmd/afakt/BUILD.bazel binary mac gazelle gazelle_js
change cmd/afakt-server/BUILD.bazel binary mac gazelle gazelle_js
change cmd/afakt-worker/BUILD.bazel binary mac gazelle gazelle_js
# In the root BUILD.bazel, only the rule that signs counts.
printf 'sh_test(\n    name = "signature_test",\n)\n\nsh_test(\n    name = "other",\n)\n' >BUILD.bazel
git add .
git commit -qm rules
BASE_SHA=$(git rev-parse HEAD)
echo '# other' >>BUILD.bazel
git commit -qam other
chosen binary gazelle gazelle_js
BASE_SHA=$(git rev-parse HEAD)
perl -pi -e 's/"signature_test",/"signature_test", size = "large",/' BUILD.bazel
git commit -qam signature
chosen binary mac gazelle gazelle_js
# Under rules/, docs, docs rules and lint test data don't count, while build files do.
change rules/README.md
change rules/docs/README.md
change rules/docs/schemas/frontmatter.schema.json
change rules/lint/tests/okf_docs/testdata/tree/docs/schemas/frontmatter.schema.json
change rules/go/BUILD.bazel binary mac agents gazelle gazelle_js
change rules/go/defs.bzl binary mac agents gazelle gazelle_js
change rules/go/go.mod binary mac agents vendor gazelle
change rules/go/go.sum binary mac agents gazelle
# Only a wholly design-system diff skips binary, mac and agents on a pull
# request or merge group. Mixed diffs and branch pushes use the usual rules.
change rules/design/defs.bzl gazelle gazelle_js
GITHUB_EVENT_NAME=merge_group chosen gazelle gazelle_js
GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/topic chosen binary mac agents gazelle gazelle_js
BASE_SHA=$(git rev-parse HEAD)
mkdir -p design
echo changed >>design/BUILD.bazel
echo changed >>rules/README.md
git add .
git commit -qm design-and-rules-docs
chosen gazelle gazelle_js
GITHUB_EVENT_NAME=merge_group chosen gazelle gazelle_js
for path in test/e2e/bundle/BUILD.bazel cmd/afakt-workload/sign.sh internal/driver/macos/files/files_darwin.go; do
  BASE_SHA=$(git rev-parse HEAD)
  mkdir -p "$(dirname "$path")"
  echo changed >>rules/design/defs.bzl
  echo changed >>"$path"
  git add .
  git commit -qm mixed-design
  chosen binary mac agents gazelle gazelle_js
  GITHUB_EVENT_NAME=merge_group chosen binary mac agents gazelle gazelle_js
done
BASE_SHA=$(git rev-parse HEAD)
git rm -q rules/design/defs.bzl
git commit -qm delete-design-rule
chosen gazelle gazelle_js
GITHUB_EVENT_NAME=merge_group chosen gazelle gazelle_js
change .github/workflows/previews-deploy.yml binary mac
# A merge group applies the same macOS selection as a pull request.
GITHUB_EVENT_NAME=merge_group change docs/src/content/docs/other.md
GITHUB_EVENT_NAME=merge_group change internal/app/app.go binary gazelle
GITHUB_EVENT_NAME=merge_group change images/vm-base/build.sh kernel amd64_image arm_image
GITHUB_EVENT_NAME=merge_group change internal/byname/shared.go mac gazelle

# Only a change to what every lint report reads shares the lint among runners,
# and only on pull requests and merge groups.
checks=(split_lint)
for path in .golangci.yml lint.bzl rules/go/private/golangci_lint.{bzl,sh} \
  rules/go/private/{driver,report}/main.go; do
  change "$path" split_lint
  GITHUB_EVENT_NAME=merge_group change "$path" split_lint
  GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main chosen
  GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/topic chosen
done
for path in rules/go/.golangci-root.yml rules/go/tests/golangci/fixture/.golangci.yml \
  rules/go/private/driver/main_test.go rules/go/defs.bzl internal/app/app.go \
  internal/app/app_test.go internal/app/testdata/input.txt .github/workflows/ci.yml \
  .github/choose-jobs.sh .github/lint-packages.sh files.bzl; do
  change "$path"
done
# pin NAME VERSION: a tool's archive in tools.bzl, a blank line after it.
pin() { printf '    http_archive(\n        name = "%s",\n        url = "%s",\n    )\n\n' "$@"; }
# tools LINTER_VERSION OTHER_VERSION SPLIT...
tools() {
  BASE_SHA=$(git rev-parse HEAD)
  { pin afakt_rules_golangci_lint_linux_x86_64 "$1" && pin afakt_rules_go_arch_lint_linux_x86_64 "$2"; } \
    >rules/go/private/tools.bzl
  git add .
  git commit -qm tools
  chosen "${@:3}"
}
tools 1 1 split_lint
tools 1 2
tools 2 2 split_lint
# Neither the Go version nor rules_go: Build and test lints every package then.
printf 'go 1.1\n' >go.mod
printf 'bazel_dep(name = "rules_go", version = "1")\n' >MODULE.bazel
git add .
git commit -qm versions
BASE_SHA=$(git rev-parse HEAD)
sed -i 's/1\.1/1.2/' go.mod
git commit -qam go
chosen
BASE_SHA=$(git rev-parse HEAD)
sed -i 's/"1"/"2"/' MODULE.bazel
git commit -qam rules_go
chosen
# A deleted or renamed input counts, and so does one among other changes.
BASE_SHA=$(git rev-parse HEAD)
git mv lint.bzl moved.bzl
git commit -qm rename
chosen split_lint
BASE_SHA=$(git rev-parse HEAD)
git rm -q .golangci.yml
echo changed >>internal/app/app.go
git commit -qam mixed
chosen split_lint
BASE_SHA=missing chosen 2>/dev/null
checks=(binary mac kernel amd64_image arm_image hostile boot agents vendor gazelle gazelle_js
  vm_pins)

# A failed query or a missing base runs everything that it can't rule out.
change internal/leaf/leaf.go gazelle
FAIL_QUERY=1 chosen binary mac kernel amd64_image arm_image hostile boot agents gazelle
BASE_SHA=missing chosen "${checks[@]}" 2>/dev/null
echo 'choose-jobs: every choice matched'
