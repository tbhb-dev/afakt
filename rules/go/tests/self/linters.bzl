# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""golangci-lint and go fix over this module's own Go code."""

load("//:defs.bzl", "go_fix_aspect_factory", "go_fix_test_factory", "golangci_lint_aspect_factory", "golangci_lint_test_factory")

self_lint = golangci_lint_aspect_factory(
    config = Label("//:.golangci.yml"),
    go_mod = Label("//:go.mod"),
)

self_lint_test = golangci_lint_test_factory(self_lint)

self_fix = go_fix_aspect_factory(go_mod = Label("//:go.mod"))

self_fix_test = go_fix_test_factory(self_fix)
