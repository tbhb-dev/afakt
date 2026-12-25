#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Times the target selection of CI with an empty output base. Temporary, for
# deciding on the format of the repository cache.
#
# Usage: measure-repo-cache.sh <downloads|unpacked> <name of the run>
set -euo pipefail

mode=${1:?} name=${2:?}
cache=$HOME/.cache/bazel-downloads
bin=$RUNNER_TEMP/bin-$name
mkdir -p "$bin"
printf 'common --repository_cache=%s\n' "$cache" >"$bin/rc"
[[ $mode == unpacked ]] || echo 'common --repo_contents_cache=' >>"$bin/rc"
real=$(command -v bazel)
printf '#!/bin/sh\nexec %q --output_base=%q --bazelrc=%q "$@"\n' "$real" "$RUNNER_TEMP/base-$name" "$bin/rc" >"$bin/bazel"
chmod +x "$bin/bazel"
td=$RUNNER_TEMP/target-determinator/target-determinator
[[ -x $td ]] || bash .github/actions/affected-targets/download.sh "$td"

base=$(git rev-parse HEAD^1)
head=$(git rev-parse HEAD)
start=$SECONDS
PATH=$bin:$PATH EVENT=pull_request BASE_SHA=$base HEAD_SHA=$head TD=$td \
  BAZEL_OPTS="--config=ci --action_env=GOPROXY=off" BUILD_TARGETS=true TIMEOUT_MINUTES=15 \
  bash .github/actions/affected-targets/select.sh
echo "MEASURED $mode $name select $((SECONDS - start)) s"
"$bin/bazel" shutdown
du -sm "$cache"/* "$RUNNER_TEMP/base-$name/external" | sed 's/^/MEASURED MiB /'
# The next run starts from nothing but the cache.
chmod -R u+w "$RUNNER_TEMP/base-$name"
rm -rf "$RUNNER_TEMP/base-$name"
