# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Bazel macro for checking arc42 documentation pages."""

load("//lint:defs.bzl", "tree_check_test")
load("//runtime:defs.bzl", "python_tool")

def arc42_docs(name, srcs, require_all_sections = True, optional_sections = [], **kwargs):
    """Checks arc42 architecture pages against the shared CUE schema."""
    flag = "--require-all-sections" if require_all_sections else "--no-require-all-sections"
    python_tool(
        name = name + ".tool",
        main = Label("//docs:check_docs.py"),
        data = [Label("//docs/schemas:docs.cue")],
        python_env = Label("@afakt_rules_python_runtime//:env"),
        tags = ["manual"],
        testonly = True,
        visibility = ["//visibility:private"],
    )
    tree_check_test(
        name = name,
        srcs = srcs,
        path_tools = [Label("@afakt_rules_cue//:cue")],
        tool = ":" + name + ".tool",
        tool_args = ["--require-cue", flag] + ["--optional-section=%s" % n for n in optional_sections],
        **kwargs
    )
