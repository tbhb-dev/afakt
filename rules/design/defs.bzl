# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Public API of afakt_rules_design."""

load("@afakt_rules//lint:defs.bzl", "tree_check_test")
load("@aspect_rules_js//js:defs.bzl", "js_run_binary")

def design_docs_test(
        name,
        srcs,
        design = "design",
        pages = "docs/src/content/docs/knowledge/design",
        **kwargs):
    """Checks the design system's component and pattern documentation pages.

    This rule knows the page layout of this design system and has one caller.
    It runs docs.test.mjs with Node's test runner over a copy of srcs.

    Args:
        name: Target name.
        srcs: Files to check, including both design and pages.
        design: Repository-relative path to the design directory.
        pages: Repository-relative path to the design documentation pages.
        **kwargs: Passed to tree_check_test.
    """
    env = dict(kwargs.pop("env", {}))
    env.setdefault("BAZEL_BINDIR", ".")
    env["AFAKT_DESIGN_DIR"] = design
    env["AFAKT_DESIGN_PAGES"] = pages
    tree_check_test(
        name = name,
        srcs = srcs,
        env = env,
        output_guard = "^# pass [1-9][0-9]*$",
        tool = Label("//:docs_test_tool"),
        **kwargs
    )

def elk_layout(name, graph, out, options, **kwargs):
    """Computes stop coordinates and connector paths for each route with ELK.

    Args:
        name: Target name.
        graph: One JS or TS module exporting a routes object. Each route has
            stops keyed by name and edges whose first three elements are
            source, destination, and label text.
        out: JSON output path relative to the package.
        options: A dict with node (width, height), label (char_width, padding,
            height), and layout (ELK option names and values).
        **kwargs: Additional arguments to js_run_binary.
    """
    js_run_binary(
        name = name,
        tool = Label("//:layout"),
        srcs = [graph],
        outs = [out],
        copy_srcs_to_bin = False,
        env = {
            "AFAKT_ELK_GRAPH": "$(execpath {})".format(graph),
            "AFAKT_ELK_OUT": "$@",
            "AFAKT_ELK_OPTIONS": json.encode(options),
        },
        **kwargs
    )
