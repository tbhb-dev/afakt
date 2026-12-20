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
exec "$vale" --no-global test project project/tests
