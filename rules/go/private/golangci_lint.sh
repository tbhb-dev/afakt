#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs golangci-lint over the packages of one build, loading them through the
# static packages driver, and writes a findings report (empty when clean). Run
# by golangci_lint_test in golangci_lint.bzl from the execution root. When
# golangci-lint does not complete, this fails without a report, so that Bazel
# caches nothing and the next build lints again.
#
# Usage: golangci_lint.sh GOLANGCI_LINT REPORT DRIVER DRIVER_CONFIG GO CONFIG
#        GO_MOD MIRROR_FILES REPORT_OUT REPO_ROOT ROOTS THREADS OTHER_BUILD
#
# GO_MOD is empty when there is none. MIRROR_FILES lists the files to copy
# into the mirror: the packages' sources, the config, go.mod and the
# config's data. ROOTS lists the packages to lint. For some, it has a line with
# the package and a file, for each of its files: there, only findings in files
# count that OTHER_BUILD leaves out, and a package without such a file isn't
# linted. OTHER_BUILD is GOOS/GOARCH/CGO, such as linux/amd64/1.

set -euo pipefail

golangci_lint=$1
report=$2
driver=$3
driver_config=$4
go=$5
config=$6
go_mod=$7
mirror_files=$8
report_out=$9
repo_root=${10}
roots=${11}
threads=${12}
IFS=/ read -r other_goos other_goarch other_cgo <<<"${13}"

root=$(pwd -P)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/golangci-lint.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
# golangci-lint resolves symlinks in its working directory and config path
# but not in source paths, and computes the relative paths that exclusion
# rules match from the two. In a sandbox every input is a symlink into the
# source tree, so the config's directory would resolve outside the sandbox.
# A mirror of real copies, at a symlink-free path, keeps both sides inside
# it; the driver reports mirrored sources at their copies.
# See the following source files in
# golangci-lint 2.15.0: pkg/fsutils/fsutils.go Getwd (EvalSymlinks of the
# working directory), EvalSymlinks and ShortestRelPath; and
# pkg/config/base_loader.go BaseLoader.setConfigDir, which takes the
# config directory from the resolved config path. Revisit if those stop
# resolving symlinks or gain an option to keep them.
tmp=$(cd "$tmp" && pwd -P)
ws="$tmp/ws"
mkdir -p "$ws" "$tmp/home"
while IFS= read -r f; do
  mkdir -p "$ws/$(dirname "$f")"
  cp "$f" "$ws/$f"
done <"$mirror_files"

goroot=$(dirname "$(dirname "$root/$go")")
export GOROOT=$goroot
export PATH="$goroot/bin:$PATH"

export GOPACKAGESDRIVER="$root/$driver"
export GOPACKAGESDRIVER_CONFIG="$tmp/driver_config"
export GOPACKAGESDRIVER_ROOT="$root"
export GOPACKAGESDRIVER_MIRROR="$ws"

# Nothing outside the sandbox: empty caches of its own, no module proxy, no
# toolchain switch, no workspace file, no telemetry. golangci-lint takes a
# lock file in TMPDIR (pkg/commands/run.go, runCommand.acquireFileLock:
# $TMPDIR/golangci-lint.lock), so with a shared TMPDIR concurrent actions
# would wait on each other or fail with "parallel golangci-lint is
# running"; a private one per action avoids that.
# --allow-parallel-runners (pkg/commands/flagsets.go) would skip the
# lock too; a private TMPDIR also keeps every other temporary file in the
# action.
export HOME="$tmp/home"
export TMPDIR="$tmp"
# Go's os.TempDir reads TMP and TEMP on Windows.
export TMP="$tmp" TEMP="$tmp"
export GOCACHE="$tmp/gocache"
export GOLANGCI_LINT_CACHE="$tmp/golangci-lint"
export GOPATH="$tmp/gopath"
export GOMODCACHE="$tmp/gopath/pkg/mod"
export GOPROXY=off
export GOTOOLCHAIN=local
export GOWORK=off
export GOTELEMETRY=off
export GOFLAGS=-mod=mod

cat "$root/$driver_config" >"$tmp/driver_config" # A copy would stay read-only.
awk -F'\t' 'NF == 1 { print "root=" $1 }' "$roots" >>"$tmp/driver_config"
awk -F'\t' 'NF == 2 { print $2 }' "$roots" | LC_ALL=C sort -u >"$tmp/files"
if [[ -s $tmp/files ]]; then
  setting() { sed -n "s/^$1=//p" "$tmp/driver_config"; }
  cgo=$(setting cgo_enabled)
  goos=$(setting goos)
  goarch=$(setting goarch)
  tags=$(setting tag)
  # The other build has its own report, on every file that it compiles. Here,
  # only the files count that it leaves out and this build compiles. Go itself
  # says which those are. It takes a while for many folders, so it's asked only
  # about those with a file that can be one of them: one that names cgo or C,
  # and for another system or architecture also one with a build line, or with
  # an underscore in its name apart from _test.
  pattern='cgo|[^[:alnum:]_]C[^[:alnum:]_]'
  by_name=0
  if [[ $other_goos/$other_goarch != "$goos/$goarch" ]]; then
    pattern+='|^//go:build '
    by_name=1
  fi
  while IFS= read -r file; do
    name=${file##*/}
    name=${name%.go}
    if { ((by_name)) && [[ ${name%_test} == *_* ]]; } || grep -qE "$pattern" "$ws/$repo_root/$file"; then
      printf '%s\n' "$file"
    fi
  done <"$tmp/files" | sed -n 's|[^/]*$||p' | sort -u >"$tmp/dirs"
  # Usage: left_out GOOS GOARCH CGO
  left_out() {
    while IFS= read -r dir; do
      (
        cd "$ws/$repo_root/$dir"
        GO111MODULE=off GOFLAGS='' CGO_ENABLED=$3 GOOS=$1 GOARCH=$2 \
          "$root/$go" list -e -find -tags "${tags//$'\n'/,}" \
          -f "{{range .IgnoredGoFiles}}{{printf \"%s%s\\n\" \"$dir\" .}}{{end}}" .
      )
    done <"$tmp/dirs" | LC_ALL=C sort
  }
  left_out "$goos" "$goarch" "$cgo" >"$tmp/here"
  left_out "$other_goos" "$other_goarch" "$other_cgo" >"$tmp/there"
  LC_ALL=C comm -13 "$tmp/here" "$tmp/there" | LC_ALL=C comm -12 - "$tmp/files" >"$tmp/only"
  LC_ALL=C comm -23 "$tmp/files" "$tmp/only" >"$tmp/others"
  awk -F'\t' -v only="$tmp/only" '
    BEGIN { while ((getline line <only) > 0) counts[line] = 1 }
    $2 in counts { print "root=" $1 }
  ' "$roots" | sort -u >>"$tmp/driver_config"
fi
if ! grep -q '^root=' "$tmp/driver_config"; then
  : >"$root/$report_out"
  exit 0
fi

# golangci-lint can crash with "concurrent map read and map write",
# "concurrent map iteration and map write", or "concurrent map writes": while
# one goroutine checks a package from source, another reads or iterates a scope
# that it still writes. Fewer threads make that rarer but don't rule it out, so
# the script starts it again after that crash. Go's race detector reported
# nothing over all of afakt's packages with 16 threads and version 2.16.0.
export GOMAXPROCS=$threads

# Run from the module root, as `golangci-lint run` would be, so the Go
# version and `relative-path-mode: gomod` come from go.mod.
base="$ws/$repo_root"
moddir=$base
if [[ -n $go_mod ]]; then
  moddir="$ws/$(dirname "$go_mod")"
fi

# The limits on findings would count for all packages together, and hide some.
lint() {
  status=0
  # Nothing from an earlier try stays. What a crashed one saved in the caches
  # can make the next one see one type as two.
  find "$tmp" -mindepth 1 -maxdepth 1 ! -name ws ! -name driver_config ! -name others -exec rm -rf {} +
  mkdir -p "$HOME"
  (
    cd "$moddir"
    "$root/$golangci_lint" run \
      --config "$ws/$config" \
      --path-mode=abs \
      --show-stats=false \
      --max-issues-per-linter=0 \
      --max-same-issues=0 \
      --output.json.path="$tmp/issues.json" \
      ./...
  ) >"$tmp/log" 2>&1 || status=$?
}

lint
# Three tries at most, and more than one only after the known crash.
for try in 2 3; do
  # 0 and 1 are a finished run, whatever the log says.
  if ((status <= 1)) || ! grep -qxE 'fatal error: concurrent map ((read|iteration) and map write|writes)' "$tmp/log"; then
    break
  fi
  echo "golangci_lint.sh: golangci-lint crashed on a concurrent map access, starting try $try of 3" >&2
  lint
done

"$root/$report" \
  -in "$tmp/issues.json" \
  -exit "$status" \
  -log "$tmp/log" \
  -base "$base" \
  -out "$root/$report_out"

if [[ -s $tmp/others ]]; then
  awk -F: -v others="$tmp/others" '
    BEGIN { while ((getline line <others) > 0) other[line] = 1 }
    !($1 in other)
  ' "$root/$report_out" >"$tmp/report"
  cp "$tmp/report" "$root/$report_out"
fi
