# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Public API of afakt_rules_design."""

load("@afakt_rules//lint:defs.bzl", "tree_check_test")
load("@aspect_rules_js//js:defs.bzl", "js_run_binary")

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

def raw_values_test(
        name,
        srcs,
        breakpoints,
        breakpoint_prefix = "layout.breakpoint.",
        allowed_paths = [],
        agent_answers = False,
        **kwargs):
    """Fails on a literal value where a design token belongs.

    A comment reading `token-check: allow <reason>`, on the declaration's line
    or alone on the line above it, exempts it. The output lists each exemption.

    Args:
        name: Target name.
        srcs: Files to scan, usually a `repo_files` target.
        breakpoints: The `values.json` file from `tokens_values`. A width in a
            media query must equal one of its breakpoints.
        breakpoint_prefix: Token names with this prefix are the breakpoints.
        allowed_paths: Paths, or path prefixes, from the repository root that
            may hold literals, such as the token sources.
        agent_answers: The files are an agent's answer, which can't grant
            itself exemptions, so a `token-check: allow` comment fails.
        **kwargs: Passed to `tree_check_test`.
    """
    tree_check_test(
        name = name,
        srcs = srcs,
        config = breakpoints,
        tool = Label("//:raw_values"),
        tool_args = [
            "--breakpoints={config}",
            "--breakpoint-prefix=" + breakpoint_prefix,
        ] + ["--allowed-path=" + path for path in allowed_paths] + (
            ["--agent-answers"] if agent_answers else []
        ),
        env = {"BAZEL_BINDIR": "."},
        output_guard = "raw values: [1-9][0-9]* files",
        **kwargs
    )
