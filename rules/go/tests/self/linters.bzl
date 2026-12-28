# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""golangci-lint over this module's own Go code, with the copy of the root's config."""

load("//:defs.bzl", "golangci_lint_test_factory")

self_lint_test = golangci_lint_test_factory(
    config = Label("//:.golangci.yml"),
    go_mod = Label("//:go.mod"),
)
