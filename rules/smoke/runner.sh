#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs Bazel in a writable copy of one rules e2e workspace and of the
# modules it consumes. rules_bazel_integration_test sets BIT_BAZEL_BINARY and
# BIT_WORKSPACE_DIR; defs.bzl sets RULES_SMOKE_WORKSPACE (the workspace's path
# in the repository) and RULES_SMOKE_COMMANDS (one Bazel command per line).
set -euo pipefail

bazel=${BIT_BAZEL_BINARY:?}
workspace_dir=${BIT_WORKSPACE_DIR:?}
workspace=${RULES_SMOKE_WORKSPACE:?}
commands=${RULES_SMOKE_COMMANDS:?}

# The runfiles hold the mirror of the repository's rules/ directory, with the
# workspace at the same path as in the repository. The relative paths in its
# local_path_override entries need that layout.
mirror=${workspace_dir%"/$workspace"}
if [[ $mirror == "$workspace_dir" ]]; then
  echo "$workspace_dir is not at $workspace" >&2
  exit 1
fi

# Short, so the server's socket path stays within the limit on macOS.
work=$(mktemp -d "${TMPDIR:-/tmp}/test.XXXXXX")
# The CI's ~/.bazelrc sets `startup --output_base` to the outer Bazel's own
# output base, which that server has locked, so name this one's explicitly; a
# startup option on the command line overrides the rc files.
startup=(--output_user_root="$work/root" --output_base="$work/base")
# On macOS, concurrent sandboxed servers can hang loading Netty native TLS.
# Use the JDK TLS provider for remote cache connections.
if [[ $OSTYPE == darwin* ]]; then
  startup+=(--host_jvm_args=-Dio.netty.handler.ssl.noOpenSsl=true)
fi
# As in the root .bazelrc. Without it, the remote cache has no results for the
# token of an agent host.
header=--remote_header=Bazel-Cache-Repository=tbhb-dev/afakt
cleanup() {
  if [[ -d $work/tree/$workspace ]]; then
    (cd "$work/tree/$workspace" && "$bazel" "${startup[@]}" shutdown) >/dev/null 2>&1 || true
  fi
  chmod -R u+w "$work" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

# Bazel passes the outer action environment to tests. The nested workspace
# needs to fetch its own Go modules, so keep any configured proxy but allow downloads.
if [[ ${GOPROXY:-} == off ]]; then
  unset GOPROXY
fi

# Zig builds its wrapper during repository resolution, inside the outer sandbox.
export HERMETIC_CC_TOOLCHAIN_CACHE_PREFIX="$work/zig-cache"

mkdir "$work/tree"
cp -RL "$mirror/rules" "$work/tree/rules"
if [[ -d $mirror/third_party ]]; then
  cp -RL "$mirror/third_party" "$work/tree/third_party"
fi
# The mirror renames BUILD files, which would make packages of its directories.
find "$work/tree" -name 'BUILD*.mirror' -print0 | while IFS= read -r -d '' file; do
  mv "$file" "${file%.mirror}"
done

cd "$work/tree/$workspace"
while IFS= read -r command; do
  [[ -n $command ]] || continue
  read -r -a words <<<"$command"
  echo "+ bazel ${words[*]} (in $workspace)" >&2
  "$bazel" "${startup[@]}" "${words[0]}" --config=ci "$header" "${words[@]:1}"
done <<<"$commands"
