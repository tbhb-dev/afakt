# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Public API of afakt_rules_design."""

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
