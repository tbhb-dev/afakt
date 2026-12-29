#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Refuses a pull request that makes one of two lists longer. outside-bazel.yml holds the
# steps that run outside `bazel test`, and own-jobs.yml the jobs that run tests beside
# the job `checks`. The rulings of 2026-12-27 and 2026-12-28 let them only get shorter.
# An entry may be renamed, because that keeps the count.
# CI passes the range of the pull request. The script runs as the merge base has
# it, so that a pull request can't change the check that judges it.
set -euo pipefail

# The interpreter with the YAML loader that the workflow checks use, as a path.
python=$(realpath "${1:?the path of the Python tool}")
cd "${GITHUB_WORKSPACE:?}"
base=$(git merge-base "${BASE_SHA:?}" "${GITHUB_SHA:?}")
self=ci/run/outside-growth.sh
if [[ -z ${OUTSIDE_GROWTH_JUDGE:-} ]] && git cat-file -e "$base:$self" 2>/dev/null; then
  judge=$(mktemp -d "${TEST_TMPDIR:?}/judge.XXXXXX")/outside-growth.sh
  git show "$base:$self" >"$judge"
  OUTSIDE_GROWTH_JUDGE=1 exec bash "$judge" "$python"
fi

# One entry is one step or job in the mapping of a workflow. The loader reads every spelling of
# a key, so a quoted key, a comment behind it and a mapping on one line count the same.
count() {
  "$python" -c 'import sys, yaml
workflows = yaml.safe_load(sys.stdin) or {}
print(sum(len(v) if isinstance(v, (dict, list)) else int(v is not None) for v in workflows.values()))'
}
status=0
check() { # LIST WHAT_TO_DO
  local before after
  # The first pull request with a list has none to compare it with.
  git cat-file -e "$base:$1" 2>/dev/null || return 0
  before=$(git show "$base:$1" | count)
  after=$(count <"$1")
  ((after > before)) || return 0
  echo "$1 has $after entries, and $before at the merge base. The list only gets shorter: $2" >&2
  status=1
}
check ci/workflows/outside-bazel.yml \
  "make the new step a Bazel test (bazel-010), or move an old one into one."
check ci/workflows/own-jobs.yml \
  "leave the tests in the job checks of ci.yml (bazel-012), or move an old job into it."
exit "$status"
