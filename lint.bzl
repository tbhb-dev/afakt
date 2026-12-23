# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The golangci-lint and go fix aspects and tests."""

load("@afakt_rules_go//:defs.bzl", "go_fix_aspect_factory", "go_fix_test_factory", "golangci_lint_aspect_factory", "golangci_lint_test_factory")

golangci_lint = golangci_lint_aspect_factory(
    config = Label("//:.golangci.yml"),
    go_mod = Label("//:go.mod"),
)

golangci_lint_test = golangci_lint_test_factory(golangci_lint)

go_fix = go_fix_aspect_factory(
    go_mod = Label("//:go.mod"),
    modules_txt = Label("//vendor:modules.txt"),
)

go_fix_test = go_fix_test_factory(go_fix)
