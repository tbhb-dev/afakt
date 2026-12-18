#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

# Bazel analyzes nogo when building Gazelle. Prepare the runner before
# go mod vendor removes the analyzers' BUILD files.
runner=$(mktemp)
trap 'rm -f "$runner"' EXIT
"${1:-bazel}" run --script_path="$runner" //:gazelle_vendor

go mod vendor
# Upstream BUILD files can regenerate checked-in protobuf code.
find vendor \( -name BUILD -o -name BUILD.bazel \) -delete
for dir in vendor vendor/github.com/envoyproxy/protoc-gen-validate vendor/go.temporal.io/server; do
  echo '# gazelle:proto disable_global' >"$dir/BUILD.bazel"
done
echo '# gazelle:map_kind go_library vendored_library //:vendor.bzl' >>vendor/BUILD.bazel
echo 'exports_files(["modules.txt"])' >>vendor/BUILD.bazel

# The plugins and rules_go's analyzer driver must share Go type identities.
for dir in vendor/fillmore-labs.com/errortype vendor/go.temporal.io/sdk/contrib/tools/workflowcheck vendor/go.uber.org/nilaway; do
  echo "# gazelle:resolve_regexp go ^golang[.]org/x/tools/(.*)$ @org_golang_x_tools//\$1:go_default_library" >"$dir/BUILD.bazel"
done

"$runner"
