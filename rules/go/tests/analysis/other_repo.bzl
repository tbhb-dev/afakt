# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""A second repository for the analysis tests, with a stand-in for a Go package."""

def _impl(repository_ctx):
    repository_ctx.file("BUILD.bazel", """\
load("@afakt_rules_go//tests/analysis:analysis_tests.bzl", "checked")

checked(
    name = "checked",
    visibility = ["//visibility:public"],
)
""")

nogo_other_repo = repository_rule(
    implementation = _impl,
    doc = "Holds `:checked`, which has a nogo result outside the tests' repository.",
)
