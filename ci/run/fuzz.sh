#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# cspell:words fuzztime
# Usage: fuzz.sh FOLDER [TEST_FILE...]
# Fuzzes each Go fuzz target for a minute, or only those in the named files. One
# failure doesn't stop the others. FOLDER gets the log of each target that
# failed, the input, and repeat.txt with the command that runs it again.
set -euo pipefail

mkdir -p "${1:?}"
out=$(cd "$1" && pwd)
shift
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
(($#)) || set -- '*_test.go' ':!vendor' ':!third_party'
bazel=${BAZEL:-bazel}

# rules_go can't build a test with the instrumentation that guides the fuzzer, so
# Go builds it from the source tree, which lacks the generated files.
"$bazel" run --config=ci //api:generate
"$bazel" run --config=ci //internal/support/faults:generate
trap 'rm -f docs/frontmatter.schema.json docs/cue/shared.cue' EXIT
cp rules/docs/schemas/frontmatter.schema.json docs/
cp rules/docs/schemas/docs.cue docs/cue/shared.cue

targets=$(git grep -oE '^func Fuzz[A-Za-z0-9_]*' -- "$@") || {
  echo 'fuzz: found no fuzz target' >&2
  exit 1
}
status=0
while IFS=: read -r file name; do
  name=${name#func }
  package=$(dirname "$file")
  log=$out/${package//\//-}-$name.log
  echo "== $name in $package"
  if CGO_ENABLED=0 timeout -k 10s 10m "$bazel" run --config=ci --noannounce_rc @rules_go//go -- \
    test -run '^$' -fuzz "^$name\$" -fuzztime 1m "./$package" </dev/null 2>&1 | tee "$log"; then
    rm "$log"
    continue
  fi
  status=1
  # Go writes the input beside the seeds. A build that fails leaves none.
  git ls-files -z --others -- "$package/testdata/fuzz/$name" | xargs -0r cp --parents -t "$out"
  {
    echo "# $name in $package. Copy the artifact's internal folder over the repository's, then run:"
    echo "bazelisk run //:gazelle_go && bazelisk test --test_filter='^$name\$' //$package:all"
  } | tee -a "$out/repeat.txt" "${GITHUB_STEP_SUMMARY:-/dev/null}"
done <<<"$targets"
exit "$status"
