#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks what lint-packages.sh selects in a repository of its own.
set -euo pipefail

script=$PWD/$1
cd "$TEST_TMPDIR"
export HOME=$PWD GIT_CONFIG_NOSYSTEM=1
git init -q repo
cd repo
git config user.name test
git config user.email test@example.com

# expect WANT BASE [keep]: then drop the change, unless told to keep it.
expect() {
  local got
  got=$(bash "$script" "$2" 2>/dev/null)
  [[ $got == "$1" ]] || {
    echo "want $1, got $got" >&2
    exit 1
  }
  [[ -z ${3:-} ]] || return 0
  git reset -q --hard
  git clean -qfd
}

mkdir -p a b/testdata api rules/go/private vendor/dep .github
touch a/BUILD.bazel a/a.go b/BUILD.bazel b/b.go b/testdata/x \
  api/BUILD.bazel api/defs.bzl \
  BUILD.bazel .bazelrc .golangci.yml lint.bzl files.bzl go.sum \
  rules/go/private/tools.bzl vendor/BUILD.bazel vendor/modules.txt \
  vendor/dep/BUILD.bazel vendor/dep/.golangci.yml \
  .github/lint-packages.sh
printf '%s\n' \
  'module example.com/repo' \
  '' \
  'go 1.27.0' \
  '' \
  'toolchain go1.27.5' \
  '' \
  'require (' \
  $'\texample.com/dep v1.0.0' \
  $'\texample.com/dep2 v1.0.0' \
  ')' \
  '' \
  'require (' \
  $'\texample.com/ind v0.4.0 // indirect' \
  ')' >go.mod
cat >MODULE.bazel <<'EOF'
module(name = "repo")

bazel_dep(name = "aspect_rules_js", version = "3.5.0")
bazel_dep(name = "rules_go", version = "0.65.0")

go_sdk = use_extension("@rules_go//go:extensions.bzl", "go_sdk")
go_sdk.from_file(go_mod = "//:go.mod")

http_archive(
    name = "afakt_rules_golangci_lint_linux_x86_64",
    url = "https://example.com/golangci-lint-2.16.0.tar.gz",
)
EOF
printf 'package a\n\nimport (\n\t"example.com/dep/sub"\n)\n' >a/a.go
printf 'package dep\n\nimport "example.com/ind"\n' >vendor/dep/dep.go
cat >b/b.go <<'EOF'
package b

// "example.com/dep"
import d2 "example.com/dep2"
EOF
git add -A
git commit -qm base

echo >>a/a.go
expect only:a HEAD
git mv a/a.go b/a.go
expect only:a,b HEAD
echo >>b/testdata/x
mkdir c && touch c/BUILD.bazel c/c.go
expect only:b,c HEAD

for file in \
  a/BUILD.bazel:only:a \
  BUILD.bazel:only: \
  api/defs.bzl:only:api \
  go.sum:only: \
  vendor/modules.txt:only: \
  vendor/dep/.golangci.yml:only: \
  vendor/dep/dep.go:only: \
  .bazelrc:all \
  .golangci.yml:all \
  lint.bzl:all \
  files.bzl:all \
  rules/go/private/tools.bzl:all \
  .github/lint-packages.sh:all; do
  echo >>"${file%%:*}"
  expect "${file#*:}" HEAD
done

# PR #943: add a module, its vendored source and a first-party importer.
echo 'require github.com/golang-jwt/jwt/v5 v5.4.0' >>go.mod
echo >>go.sum
echo >>vendor/modules.txt
mkdir -p vendor/github.com/golang-jwt/jwt/v5
touch vendor/github.com/golang-jwt/jwt/v5/BUILD.bazel vendor/github.com/golang-jwt/jwt/v5/parser.go
mkdir -p internal/adapter/outbound/secretprovider/githubapp
touch internal/adapter/outbound/secretprovider/githubapp/BUILD.bazel
printf 'package githubapp\n\nimport "github.com/golang-jwt/jwt/v5"\n' >internal/adapter/outbound/secretprovider/githubapp/githubapp.go
git add -A
expect only:,internal/adapter/outbound/secretprovider/githubapp HEAD

# A module change with only a vendored importer selects nothing.
sed -i.bak 's|example.com/ind v0.4.0|example.com/ind v0.5.0|' go.mod
rm -f go.mod.bak
echo >>go.sum
echo >>vendor/modules.txt
echo >>vendor/dep/dep.go
expect only: HEAD

# New module in go.mod: only root package.
awk '{print} /example.com\/dep2 v1.0.0/{print "\texample.com/new v0.1.0"}' go.mod >go.mod.new
mv go.mod.new go.mod
expect only: HEAD

# New version of a module: root package plus direct importers only.
sed -i.bak 's|example.com/dep v1.0.0|example.com/dep v1.1.0|' go.mod
rm -f go.mod.bak
echo >>vendor/dep/dep.go
expect only:,a HEAD

sed -i.bak 's|example.com/dep2 v1.0.0|example.com/dep2 v1.1.0|' go.mod
rm -f go.mod.bak
expect only:,b HEAD

# Indirect-to-direct promotion with the same version: only root package.
sed -i.bak '/example.com\/ind/d' go.mod
awk '{print} /example.com\/dep2 v1.0.0/{print "\texample.com/ind v0.4.0"}' go.mod >go.mod.new
mv go.mod.new go.mod
rm -f go.mod.bak
expect only: HEAD

# New Go version in go.mod (go line and toolchain line): all.
sed -i.bak 's/^go 1.27.0$/go 1.28.0/' go.mod
rm -f go.mod.bak
expect all HEAD

sed -i.bak 's/^toolchain go1.27.5$/toolchain go1.27.6/' go.mod
rm -f go.mod.bak
expect all HEAD

# Unrelated change in MODULE.bazel: only root package.
sed -i.bak 's/3.5.0/3.6.0/' MODULE.bazel
rm -f MODULE.bazel.bak
expect only: HEAD

# Comment mentioning rules_go in MODULE.bazel: only root package.
echo '# rules_go note' >>MODULE.bazel
expect only: HEAD

# Changed Go SDK in MODULE.bazel: all.
sed -i.bak 's|go_sdk.from_file(go_mod = "//:go.mod")|go_sdk.download(version = "1.28.0")|' MODULE.bazel
rm -f MODULE.bazel.bak
expect all HEAD

# Changed linter version in MODULE.bazel: all.
sed -i.bak 's/2.16.0/2.17.0/' MODULE.bazel
rm -f MODULE.bazel.bak
expect all HEAD

# Changed rules_go version in MODULE.bazel: all.
sed -i.bak 's/0.65.0/0.66.0/' MODULE.bazel
rm -f MODULE.bazel.bak
expect all HEAD

# The packages with a Go file that macOS builds without cgo and Linux doesn't.
mkdir -p mac/{named,windows,notlinux,shared,other,neither,cgo,tagged}
for dir in mac/*; do
  touch "$dir/BUILD.bazel"
  echo 'package p' >"$dir/p.go"
done
echo 'package p' >mac/named/a_darwin_test.go
echo 'package p' >root_darwin.go
echo 'package p' >mac/tagged/a_darwin.go
echo 'tags = ["no-go-lint"]' >mac/tagged/BUILD.bazel
printf '//go:build cgo\n\npackage p\n' >mac/cgo/a_darwin.go
constrain() { printf '//go:build %s\n\npackage p\n' "$2" >"mac/$1/${3:-a}.go"; }
constrain windows '(darwin && arm64) || windows'
constrain notlinux '!linux'
constrain shared 'linux || darwin'
constrain other '!darwin'
constrain neither '!linux && !darwin'
constrain cgo 'darwin && cgo' b
macos=mac/named,mac/notlinux,mac/windows
# Before the commit, Git doesn't track the files.
expect "only:,mac/cgo,mac/named,mac/neither,mac/notlinux,mac/other,mac/shared,mac/tagged,mac/windows;macos:$macos" \
  HEAD keep
git add -A
git commit -qm macos

echo >>mac/named/p.go
echo >>a/a.go
expect 'only:a,mac/named;macos:mac/named' HEAD
echo >>mac/shared/a.go
expect only:mac/shared HEAD
echo >>.golangci.yml
expect "all;macos:$macos" HEAD
touch 'a/x;y'
expect "all;macos:$macos" HEAD

# A package whose name breaks the list stops the script.
mkdir 'mac/x;y'
touch 'mac/x;y/BUILD.bazel' 'mac/x;y/a_darwin.go'
if bash "$script" HEAD >out 2>/dev/null || [[ -s out ]]; then
  echo "printed a selection without the Mac files: $(<out)" >&2
  exit 1
fi
git clean -qfd
git rm -qr mac root_darwin.go
git commit -qm 'no macos'

# No change and unknown base: all.
expect all HEAD
echo >>a/a.go
expect all nothing
