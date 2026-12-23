# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""go fix over the fixture modules."""

load("//:defs.bzl", "go_fix_aspect_factory", "go_fix_test_factory")

modern_fix = go_fix_aspect_factory(go_mod = Label("//tests/gofix/modern:go.mod"))

modern_fix_test = go_fix_test_factory(modern_fix)

outdated_fix = go_fix_aspect_factory(go_mod = Label("//tests/gofix/outdated:go.mod"))

outdated_fix_test = go_fix_test_factory(outdated_fix)

facts_fix = go_fix_aspect_factory(go_mod = Label("//tests/gofix/facts:go.mod"))

facts_fix_test = go_fix_test_factory(facts_fix)
