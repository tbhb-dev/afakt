# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The golangci-lint test."""

load("@afakt_rules_go//:defs.bzl", "golangci_lint_test_factory")

golangci_lint_test = golangci_lint_test_factory(
    config = Label("//:.golangci.yml"),
    go_mod = Label("//:go.mod"),
)
