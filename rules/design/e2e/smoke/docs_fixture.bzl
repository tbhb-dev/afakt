# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Minimal documentation fixture for design_docs_test smoke tests."""

load("@bazel_skylib//rules:write_file.bzl", "write_file")

_COMPONENTS = [
    ("Link", "Link", "link"),
    ("CodeBlock", "Code block", "code-block"),
    ("InlineCode", "Inline code", "inline-code"),
    ("Kbd", "Kbd", "kbd"),
    ("TextField", "Text field", "text-field"),
    ("TextArea", "Text area", "text-area"),
    ("NumberInput", "Number input", "number-input"),
    ("Combobox", "Combobox", "combobox"),
    ("Multiselect", "Multiselect", "multiselect"),
    ("DateAndTimeRange", "Date and time range", "date-and-time-range"),
]

def _write(prefix, rel, content):
    name = (prefix + "_" + rel).replace("/", "_").replace(".", "_").replace("-", "_")
    write_file(name = name, out = prefix + "/" + rel, content = content)
    return ":" + name

def _index_mdx(title, status = "experimental", wrong_order = False):
    first, second = ("States", "Anatomy") if wrong_order else ("Anatomy", "States")
    return [
        "---",
        "title: " + title,
        "description: " + title + " component.",
        "status: " + status,
        "---",
        "",
        "<Example />",
        "",
        "## When to use",
        "",
        "Use " + title + ".",
        "",
        "## " + first,
        "",
        title + " " + first.lower() + ".",
        "",
        "## " + second,
        "",
        title + " " + second.lower() + ".",
        "",
        "## Phone",
        "",
        title + " on phone.",
        "",
    ]

def _code_mdx(name, include_props_table = True):
    lines = [
        'import source from "@afakt/ui/' + name + "/" + name + '.tsx?raw"',
        "",
        "## Props",
        "",
        "### " + name,
        "",
    ]
    if include_props_table:
        lines.extend(['<PropsTable source={source} of="' + name + '" />', ""])
    return lines

def _emit_tree(design, pages, include_props_table = True, wrong_order = False, link_status = "experimental"):
    files = [
        _write(design, "packages/ui/index.ts", [
            "export { " + ", ".join([name for name, _, _ in _COMPONENTS]) + " }",
            "",
        ]),
        _write(design, "docs/placeholder.ts", ["export const doc = true", ""]),
        _write(design, "storybook/placeholder.ts", ["export const storybook = true", ""]),
        _write(pages, "patterns/alarms.mdx", [
            "## Problem",
            "",
            "Show levels.",
            "",
            "## Rules",
            "",
            "See [levels](/knowledge/engineering/architecture/alarms/#levels),",
            "[states](/knowledge/engineering/architecture/alarms/#the-life-of-an-alarm),",
            "and [shelving](/knowledge/engineering/architecture/alarms/delivery/#shelving).",
            "",
            "## Components used",
            "",
            "Alarm badge.",
            "",
        ]),
    ]
    for name, title, slug in _COMPONENTS:
        is_link = name == "Link"
        files.extend([
            _write(design, "packages/ui/" + name + "/" + name + ".tsx", [
                "export function " + name + "() { return null }",
                "",
            ]),
            _write(design, "packages/ui/" + name + "/" + name + ".stories.tsx", [
                "export default {",
                "  title: 'Components/" + title + "',",
                "  component: " + name + ",",
                "  tags: ['experimental'],",
                "}",
                "",
            ]),
            _write(pages, "components/section/" + slug + "/index.mdx", _index_mdx(
                title,
                status = link_status if is_link else "experimental",
                wrong_order = wrong_order and is_link,
            )),
            _write(pages, "components/section/" + slug + "/code.mdx", _code_mdx(
                name,
                include_props_table = include_props_table or not is_link,
            )),
            _write(pages, "components/section/" + slug + "/accessibility.mdx", [
                "## Keyboard and speech",
                "",
                title + " keyboard behavior.",
                "",
            ]),
        ])
    return files

def docs_fixture(design, pages):
    """Generates one passing tree and three single-fault trees for design_docs_test."""
    return struct(
        ok = _emit_tree(design, pages),
        missing_props = _emit_tree("missing_props_" + design, "missing_props_" + pages, include_props_table = False),
        wrong_headings = _emit_tree("wrong_headings_" + design, "wrong_headings_" + pages, wrong_order = True),
        mismatched_status = _emit_tree("mismatched_status_" + design, "mismatched_status_" + pages, link_status = "preview"),
    )
