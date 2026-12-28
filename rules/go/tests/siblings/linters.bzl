# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""golangci-lint tests for the sibling-module fixture."""

load("//:defs.bzl", "golangci_lint_test_factory")

app_lint_test = golangci_lint_test_factory(
    config = Label("//tests/siblings/app:.golangci.yml"),
    go_mod = Label("//tests/siblings/app:go.mod"),
)

lib_lint_test = golangci_lint_test_factory(
    config = Label("//tests/siblings/lib:.golangci.yml"),
    go_mod = Label("//tests/siblings/lib:go.mod"),
)
