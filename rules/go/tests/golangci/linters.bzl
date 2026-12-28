# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""golangci-lint tests over the fixture module, for the tests of this package."""

load("//:defs.bzl", "golangci_lint_test_factory")

fixture_lint_test = golangci_lint_test_factory(
    config = Label("//tests/golangci/fixture:.golangci.yml"),
    go_mod = Label("//tests/golangci/fixture:go.mod"),
)

# A config golangci-lint rejects, for the proof that a run that does not
# complete fails the test.
broken_lint_test = golangci_lint_test_factory(
    config = Label("//tests/golangci/broken:.golangci.yml"),
)

# Not given the go.mod beside the config, which must therefore stay unread.
outside_lint_test = golangci_lint_test_factory(
    config = Label("//tests/golangci/outside:.golangci.yml"),
)
