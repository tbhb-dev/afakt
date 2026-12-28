#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Refuses a pull request that makes ci/workflows/outside-bazel.yml longer. The list
# holds the steps that run outside `bazel test`, and the ruling of 2026-12-27 lets
# it only get shorter. A step may be renamed, because that keeps the count.
# CI passes the range of the pull request. The script runs as the merge base has
# it, so that a pull request can't change the check that judges it.
set -euo pipefail

# The interpreter with the YAML loader that the workflow checks use, as a path.
python=$(realpath "${1:?the path of the Python tool}")
cd "${GITHUB_WORKSPACE:?}"
base=$(git merge-base "${BASE_SHA:?}" "${GITHUB_SHA:?}")
list=ci/workflows/outside-bazel.yml
self=ci/run/outside-growth.sh
if [[ -z ${OUTSIDE_GROWTH_JUDGE:-} ]] && git cat-file -e "$base:$self" 2>/dev/null; then
  judge=$(mktemp -d "${TEST_TMPDIR:?}/judge.XXXXXX")/outside-growth.sh
  git show "$base:$self" >"$judge"
  OUTSIDE_GROWTH_JUDGE=1 exec bash "$judge" "$python"
fi

# One entry is one step in the mapping of a workflow. The loader reads every spelling of
# a key, so a quoted key, a comment behind it and a mapping on one line count the same.
count() {
  "$python" -c 'import sys, yaml
workflows = yaml.safe_load(sys.stdin) or {}
print(sum(len(v) if isinstance(v, (dict, list)) else int(v is not None) for v in workflows.values()))'
}
before=$(git show "$base:$list" | count)
after=$(count <"$list")
if ((after > before)); then
  echo "$list has $after entries, and $before at the merge base. The list only gets shorter:" \
    "make the new step a Bazel test (bazel-010), or move an old one into one." >&2
  exit 1
fi
