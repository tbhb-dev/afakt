#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

# Try again after any proxy error, as .bazelrc does.
GOPROXY='https://proxy.golang.org|https://proxy.golang.org/,direct' go mod vendor

# containerd's programs report the version that go.mod requires.
containerd=github.com/containerd/containerd/v2
version=$(awk -v module="$containerd" '{sub(/^require[ \t]+/, "")} $1 == module && $2 ~ /^v/ && !/\/\/ indirect/ {print $2}' go.mod)
if [[ ! $version =~ ^v[0-9][0-9A-Za-z.+-]*$ ]]; then
  echo "go.mod needs exactly one direct requirement of $containerd, not: '$version'" >&2
  exit 1
fi
printf '"""The version of containerd that go.mod requires."""\n\nCONTAINERD_VERSION = "%s"\n' "$version" >vendor/containerd.bzl

# The driver gets x/tools from the rules module, while Go vendors the root pin.
driver=$(awk '$1 == "golang.org/x/tools" {print $2}' rules/go/go.mod)
vendored=$(awk '$1 == "#" && $2 == "golang.org/x/tools" {print $3}' vendor/modules.txt)
if [[ -z $driver || $driver != "$vendored" ]]; then
  echo "golang.org/x/tools must match in rules/go/go.mod ($driver) and vendor/modules.txt ($vendored)" >&2
  exit 1
fi

# Upstream agent instructions apply to their source repositories.
find vendor -type f \( -name AGENTS.md -o -name CLAUDE.md \) -delete

# Upstream BUILD files can regenerate checked-in protobuf code.
find vendor \( -name BUILD -o -name BUILD.bazel \) -delete
for dir in vendor vendor/github.com/envoyproxy/protoc-gen-validate vendor/go.temporal.io/server; do
  echo '# gazelle:proto disable_global' >"$dir/BUILD.bazel"
done
echo '# gazelle:map_kind go_library vendored_library //:vendor.bzl' >>vendor/BUILD.bazel
echo 'exports_files(["modules.txt"])' >>vendor/BUILD.bazel
# The VM image has containerd's license texts beside its programs.
echo 'exports_files(["LICENSE", "NOTICE"])' >"vendor/$containerd/BUILD.bazel"
# Every program in this folder goes into the guest.
echo '# gazelle:map_kind go_binary vendored_binary //:vendor.bzl' >"vendor/$containerd/cmd/BUILD.bazel"

# vendored_binary leaves out these plugins with its build tags, and btrfs with
# pure Go. Gazelle ignores both, and would make the daemon depend on them.
for plugin in btrfs_linux.go cri.go devmapper_linux.go zfs_linux.go; do
  if [[ ! -f vendor/$containerd/cmd/containerd/builtins/$plugin ]]; then
    echo "containerd $version has no cmd/containerd/builtins/$plugin to leave out" >&2
    exit 1
  fi
  echo "# gazelle:exclude $plugin"
done >"vendor/$containerd/cmd/containerd/builtins/BUILD.bazel"

# wazero's assembly names its Go functions by their upstream package path.
echo '# gazelle:importmap_prefix github.com/tetratelabs/wazero' >vendor/github.com/tetratelabs/wazero/BUILD.bazel

# The plugins and rules_go's analyzer driver must share Go type identities.
for dir in vendor/fillmore-labs.com/errortype vendor/go.temporal.io/sdk/contrib/tools/workflowcheck vendor/go.uber.org/nilaway; do
  echo "# gazelle:resolve_regexp go ^golang[.]org/x/tools/(.*)$ @org_golang_x_tools//\$1:go_default_library" >"$dir/BUILD.bazel"
done

# rapid is for tests only. Bazel refuses to build a program that depends on it.
echo 'package(default_testonly = True)' >vendor/pgregory.net/rapid/BUILD.bazel

# go mod vendor removes the BUILD files needed to analyze the root //:nogo.
# Build Gazelle in the independent Go rules workspace and target the root.
root=$PWD
cd rules/go
# CI shares an output base. A link to its execroot cycles back into the root rules/ watch.
"${1:-bazel}" run --symlink_prefix=/ @gazelle//cmd/gazelle -- -repo_root="$root" -external=vendored "$root/vendor"
