# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Report soft line breaks in Markdown paragraphs outside block quotes."""

import re
import sys
from itertools import pairwise
from pathlib import Path
from typing import TYPE_CHECKING

from markdown_it import MarkdownIt

if TYPE_CHECKING:
    from collections.abc import Iterator

MARKDOWN = MarkdownIt().enable("table")
FRONTMATTER = re.compile(r"\A(---|\+\+\+)\n.*?\n\1[ \t]*(?:\n|$)", re.DOTALL)
MDX = re.compile(
    r"^[ \t]*(?:"
    r"import\s+(?:[^;'\"\n]*|\{[^}]*\}\s+from\s+)['\"][^'\"\n]+['\"];?"
    r"|\{/\*.*?\*/\}"
    r"|</?[A-Za-z][^>]*>(?:[^\n]*</[A-Za-z][^>]*>)?"
    r")[ \t]*$",
    re.MULTILINE | re.DOTALL,
)


def blank(match: re.Match[str]) -> str:
    """Keep source positions when removing non-Markdown blocks."""
    return "\n" * match[0].count("\n")


def wrapped(path: Path) -> Iterator[int]:
    text = FRONTMATTER.sub(blank, path.read_text(encoding="utf-8"))
    if path.suffix == ".mdx":
        text = MDX.sub(blank, text)
    if path.name == "PULL_REQUEST_TEMPLATE.md":
        # The guidance paragraphs live inside HTML comments.
        text = text.replace("<!--", "").replace("-->", "")
    tokens = MARKDOWN.parse(text)
    quote_depth = 0
    for start, body in pairwise(tokens):
        if start.type == "blockquote_open":
            quote_depth += 1
        elif start.type == "blockquote_close":
            quote_depth -= 1
        if start.type != "paragraph_open" or quote_depth or not start.map:
            continue
        # A line that starts with ": " is a definition list entry, not a wrap.
        if any(
            child.type == "softbreak" and not following.content.startswith(": ")
            for child, following in pairwise(body.children or ())
        ):
            yield start.map[0] + 1


def main() -> int:
    count = 0
    failed = False
    for path in sorted(Path().rglob("*.md*")):
        if path.suffix not in {".md", ".mdx"} or not path.is_file():
            continue
        if {"vendor", "third_party", "node_modules", "testdata"}.intersection(
            path.parts
        ):
            continue
        count += 1
        for line in wrapped(path):
            sys.stderr.write(f"{path}:{line}: keep the paragraph on one line\n")
            failed = True
    sys.stdout.write(f"Checked {count} Markdown files\n")
    return int(failed or not count)


if __name__ == "__main__":
    raise SystemExit(main())
