#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks outside-growth.sh on small repositories.
set -euo pipefail
script=$PWD/ci/run/outside-growth.sh
python=$(realpath "${1:?the path of the Python tool}")
scratch=$(mktemp -d "${TEST_TMPDIR:?}/growth.XXXXXX")
repo=$scratch/repo
git init -q "$repo"
cd "$repo"
git config user.name Test
git config user.email test@example.org
mkdir -p ci/workflows ci/run
list=ci/workflows/outside-bazel.yml

# entries N: a list with N entries in two workflows, and one with a second line.
entries() {
  printf '%s\n' '---' '# Comment.' 'ci.yml:'
  for ((i = 1; i <= $1; i++)); do printf '  Step %d: Reason.\n' "$i"; done
  printf '%s\n' '  Long: A reason' '    that goes on.' 'other.yml:' '  Own: Reason.'
}
commit() { git add -A && git commit -qm "$1" && git rev-parse HEAD; }
entries 3 >"$list"
base=$(commit base)

# run WANT: whether the check passes at the working tree, after a commit.
run() {
  local head status=0
  head=$(commit step)
  GITHUB_WORKSPACE=$repo BASE_SHA=$base GITHUB_SHA=$head TEST_TMPDIR=$scratch \
    bash "$script" "$python" 2>"$scratch/err" || status=$?
  [[ $status == "$1" ]] || { echo "want status $1, got $status: $(<"$scratch/err")" >&2 && exit 1; }
  git reset -q --hard "$base"
}
# Nothing changed, but a commit needs a change.
echo x >file && run 0
entries 2 >"$list" && run 0
entries 3 | sed 's/Step 3/Renamed step/' >"$list" && run 0
entries 3 | sed 's/Reason/Another reason/' >"$list" && run 0
entries 4 >"$list" && run 1
{
  entries 3
  printf '  Another: Reason.\n'
} >"$list" && run 1
# One step swapped for another in a second workflow keeps the count, and two don't.
{
  entries 2
  printf '  Another: Reason.\n'
} >"$list" && run 0
{
  entries 2
  printf '  Another: Reason.\n  A third: Reason.\n'
} >"$list" && run 1
{
  entries 2
  printf 'new.yml:\n  New: Reason.\n  New two: Reason.\n'
} >"$list" && run 1
# Another form of the same YAML counts the same: a quoted key, a comment behind the key,
# and a mapping on one line.
entries 3 | sed 's/^ci.yml:$/"ci.yml":/' >"$list" && run 0
{
  entries 3 | sed 's/^ci.yml:$/"ci.yml":/'
  printf '  Another: Reason.\n'
} >"$list" && run 1
{
  entries 3 | sed 's/^ci.yml:$/ci.yml:  # The CI workflow./'
  printf '  Another: Reason.\n'
} >"$list" && run 1
{
  entries 3
  printf 'new.yml: {New: Reason, New two: Reason}\n'
} >"$list" && run 1
{
  entries 3
  printf 'new.yml: {New: Reason}\n'
} >"$list" && run 1
# The list of jobs counts apart from the list of steps, from the first merge base with it.
jobs=ci/workflows/own-jobs.yml
entries 1 >"$jobs" && run 0
entries 1 >"$jobs"
base=$(commit jobs)
entries 2 >"$jobs" && run 1
entries 0 >"$jobs" && run 0
entries 0 >"$jobs" && entries 4 >"$list" && run 1
entries 2 >"$jobs" && entries 2 >"$list" && run 1
rm "$jobs" && run 1
# A reason on a second line is not another entry.
entries 3 | sed 's/that goes on\./that goes on\n    and on./' >"$list" && run 0

# The merge base's copy of the script judges, so a change can't loosen it.
printf '#!/usr/bin/env bash\nexit 1\n' >ci/run/outside-growth.sh
base=$(commit judge)
echo x >file && run 1
printf '#!/usr/bin/env bash\nexit 0\n' >ci/run/outside-growth.sh
entries 3 >"$list" && run 1
