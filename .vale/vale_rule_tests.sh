#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs the test cases of the afakt and project Vale rules with Vale's own test
# command. Each rule in .vale/afakt has a .test.yml file in its tests folder,
# and --coverage fails a rule that no case exercises. The project rules are
# copies of package rules, and only the ones changed here have test cases.

set -euo pipefail

vale="$PWD/$1"
cd .vale
"$vale" --no-global test --coverage afakt afakt/tests
"$vale" --no-global test project project/tests
cd ..

# Lint the test records with the real views and section patterns, but only the project rules, because the packages aren't here.
# A view that no longer reads a field gives no error, so compare the lines that Vale reports with the ones that have the word.
tree="$TEST_TMPDIR/tree"
mkdir -p "$tree/docs/src"/{requirements,constraints,needs,alarms,events,rules/engineering/go}
cp -RL .vale "$tree/.vale"
sed -E '/^(Packages|Vocab|[A-Za-z-]+\.[A-Za-z-]+) *=/d; /^  https:/d; s/^(BasedOnStyles = )Vale,.*/\1project/' .vale.ini >"$tree/.vale.ini"
cp .vale/config/views/tests/requirement*.yaml "$tree/docs/src/requirements"
cp .vale/config/views/tests/constraint*.yaml "$tree/docs/src/constraints"
cp .vale/config/views/tests/need*.yaml "$tree/docs/src/needs"
cp .vale/config/views/tests/alarm*.yaml "$tree/docs/src/alarms"
cp .vale/config/views/tests/event*.yaml "$tree/docs/src/events"
cp .vale/config/views/tests/rules*.yaml "$tree/docs/src/rules/engineering/go"
cd "$tree"
grep -rin terminate docs/src | grep -v '# not prose' | cut -d: -f1,2 | sort >expected
"$vale" --no-global --no-exit --output=line docs/src >report
grep -i terminate report | cut -d: -f1,2 | sort -u >found
if ! diff expected found; then
  echo "vale: the views in .vale/config/views don't read the lines marked <, or read the ones marked >" >&2
  cat report >&2
  exit 1
fi
