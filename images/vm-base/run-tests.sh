#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# Run from the test's package with the caller's assets and private log directory.
# Record failures in status so the caller can still run the remaining binaries.
# The callers define root, assets and dir, and read status after all runs.
# shellcheck disable=SC2034,SC2154
run() {
  local package=$1 binary=$2 mode=$3 listed name pattern='' child_status=0
  local -a expected=() flags=(-test.v -test.timeout=8m)
  shift 3
  if (($#)); then
    pattern=$(
      IFS='|'
      printf '^(%s)$' "$*"
    )
  fi

  case $mode in
  except)
    if ! listed=$(cd "$root/$package" && AFAKT_VZ_TEST=$assets "$binary" -test.list '^Test'); then
      printf '%s: test discovery failed\n%s\n' "$package" "$listed" >&2
      status=1
      return 0
    fi
    for name in "$@"; do
      if [[ $'\n'$listed$'\n' != *$'\n'"$name"$'\n'* ]]; then
        printf '%s: excluded test %s was not found\n' "$package" "$name" >&2
        status=1
        return 0
      fi
    done
    while IFS= read -r name; do
      if [[ $name == Test* && (-z $pattern || ! $name =~ $pattern) ]]; then
        expected+=("$name")
      fi
    done <<<"$listed"
    if [[ -n $pattern ]]; then flags+=(-test.skip="$pattern"); fi
    ;;
  only)
    expected=("$@")
    flags+=(-test.run="$pattern")
    ;;
  *)
    printf '%s: unknown test selection mode %s\n' "$package" "$mode" >&2
    status=1
    return 0
    ;;
  esac
  if [[ -z ${expected[0]:-} ]]; then
    printf '%s: no tests selected\n' "$package" >&2
    status=1
    return 0
  fi

  # With job control off, Bash makes asynchronous children ignore SIGINT.
  set -m
  (cd "$root/$package" && AFAKT_VZ_TEST=$assets exec "$binary" "${flags[@]}") \
    </dev/null >"$dir/test.log" 2>&1 &
  set +m
  wait "$!" || child_status=$?

  cat "$dir/test.log"
  mv "$dir/test.log" "$dir/done.log"
  if ((child_status != 0)); then
    printf '%s: test binary exited with status %s\n' "$package" "$child_status" >&2
    status=1
  fi
  if grep -q -e '--- SKIP:' "$dir/done.log"; then
    printf '%s: a test was skipped\n' "$package" >&2
    status=1
  fi
  for name in "${expected[@]}"; do
    if ! grep -q -e "^--- PASS: $name " "$dir/done.log"; then
      printf '%s: %s did not pass\n' "$package" "$name" >&2
      status=1
    fi
  done
  return 0
}
