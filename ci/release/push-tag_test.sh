#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks push-tag.sh against a real remote, with a stand-in git whose push fails.
set -euo pipefail

script="$PWD/ci/release/push-tag.sh"
dir=$(mktemp -d "${TEST_TMPDIR:?}/push-tag.XXXXXX")
trap 'rm -rf "$dir"' EXIT
real=$(command -v git)
export DIR=$dir REAL=$real
mkdir "$dir/bin"
# The first FAILS pushes fail, for REASON. With ARRIVES, the tag gets there all the same.
cat >"$dir/bin/git" <<'STUB'
#!/usr/bin/env bash
if [[ $1 == push ]]; then
  echo push >>"$DIR/calls"
  if (($(grep -c push "$DIR/calls") <= FAILS)); then
    [[ -z ${ARRIVES:-} ]] || "$REAL" "$@"
    echo " ! [remote rejected] (${REASON:-no reason})" >&2
    exit 1
  fi
fi
exec "$REAL" "$@"
STUB
cat >"$dir/bin/sleep" <<'STUB'
#!/usr/bin/env bash
echo pause >>"$DIR/calls"
STUB
chmod +x "$dir/bin/"*

git init -q --bare "$dir/remote"
git init -q -b main "$dir/work"
cd "$dir/work"
git config user.name test
git config user.email test@example.org
git config commit.gpgsign false
git config tag.gpgsign false
git remote add origin "$dir/remote"
git commit -qm first --allow-empty
tag=v0.1.0-dev.1+abcdef0
git tag -a "$tag" -m "$tag"

# check NAME STATUS CALLS: runs the script, and compares what it did.
check() {
  local status=0 calls
  : >"$dir/calls"
  PATH="$dir/bin:$PATH" "$script" "$tag" >"$dir/output" 2>&1 || status=$?
  calls=$(tr '\n' ' ' <"$dir/calls")
  [[ $status == "$2" && $calls == "$3 " ]] && return
  echo "$1: status $status, calls $calls" >&2
  cat "$dir/output" >&2
  exit 1
}
# there: whether the remote has the tag.
there() { git ls-remote --exit-code origin "refs/tags/$tag" >/dev/null; }

FAILS=3 check 'always fails' 1 'push pause push pause push'
if there; then exit 1; fi
FAILS=2 check 'fails twice' 0 'push pause push pause push'
there
# A re-run signs a new tag for the same commit, and the remote refuses it.
git tag -fa "$tag" -m again >/dev/null
FAILS=0 check 'there already' 0 push
git commit -qm second --allow-empty
git tag -fa "$tag" -m "$tag" >/dev/null
FAILS=0 check 'names another commit' 1 push
git push -q origin ":refs/tags/$tag"
FAILS=1 ARRIVES=1 check 'arrives, but the push fails' 0 push
git push -q origin ":refs/tags/$tag"

# GitHub's words for a commit whose workflow files it doesn't take from a job.
export REASON="refusing to allow a GitHub App to create or update workflow ci.yml without workflows permission"
FAILS=3 check 'refused, and main unknown' 1 'push pause push pause push'
git push -q origin main
FAILS=3 check 'refused, and no newer release' 1 'push pause push pause push'
git commit -qm third --allow-empty
git push -q origin main
FAILS=3 check 'refused, and a newer release follows' 0 push
grep -q "^::warning::$tag stays without a tag" "$dir/output"
if there; then exit 1; fi
REASON='no reason' FAILS=3 check 'fails for another reason' 1 'push pause push pause push'
echo 'push-tag: every case matched'
