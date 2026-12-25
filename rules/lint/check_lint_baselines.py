# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Reject growing lint allowances between the merge base and the PR head."""

import argparse
import os
import re
import sys
import tokenize
from collections import Counter
from io import BytesIO
from pathlib import Path
from typing import NamedTuple

from lint.private.git_read import GitError, git_output
from lint.private.instruction_budgets import check_instruction_budgets

IGNORED_DRAFT = ".github/PULL_REQUEST_DRAFT.md"
GO_MODULE_LIMIT, GO_TEST_LIMIT, MIN_WORDS, MAX_WORDS = 400, 800, 5, 12
SHOWN_LIMIT, GEN_SCAN_LINES = 3, 10
GO_GENERATED = re.compile(r"// Code generated .* DO NOT EDIT\.")
GENERATED_HEADER = re.compile(r"(?:Code|Auto)generated .* DO NOT EDIT", re.IGNORECASE)
GO_TOKEN = re.compile(
    r"""//[^\n]*|/\*[\s\S]*?\*/|`[^`]*`|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'"""
)
TOKEN = re.compile(
    r"""//[^\n]*|/\*[\s\S]*?\*/|<!--[\s\S]*?-->|`(?:\\.|[^`\\])*`"""
    r"""|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'"""
)
EXCLUDED_PATH = re.compile(
    r"(?:^|/)(?:vendor|third_party|testdata|fixtures|goldens?|(?:__)?snapshots__)(?:/|$)"
    r"|(?:^|/)(?:go\.sum|pnpm-lock\.yaml|package-lock\.json)$"
    r"|\.(?:lock|svg|png|min\.(?:js|css)|golden|snap)$|\.golden\."
)
MD_FENCE = re.compile(r"^[ \t]*(```|~~~)")
MD_COMMENT = re.compile(r"<!--([\s\S]*?)-->|\{/\*([\s\S]*?)\*/\}")
HASH_COMMENT = re.compile(
    r"""(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')|((?:^|[ \t])#[^\n]*)"""
)
POINTER = re.compile(
    r"\b(?:(?:as|see|like)\s+(?:above|below)|same\s+(?:as|reason|here)|ditto|idem|likewise)\b",
    re.IGNORECASE,
)
WORD = re.compile(r"[A-Za-z0-9]+(?:'[A-Za-z0-9]+)?")
C_EXT = re.compile(
    r"\.(?:[jt]sx?|m[jt]s|c[jt]s|s?css|astro|c|cc|cpp|h|rs|java)$", re.IGNORECASE
)
MD_EXT = re.compile(r"\.(?:mdx?|html?|xml)$", re.IGNORECASE)
HASH_PATH = re.compile(
    r"(?:^|/)(?:BUILD(?:\.bazel)?|WORKSPACE|Makefile|Dockerfile)$"
    r"|\.(?:sh|bash|zsh|bats|ya?ml|toml|bzl|ini|cfg|mk|bazelrc|env)$",
    re.IGNORECASE,
)
GREP_PATTERN = (
    r"nolint|ast-grep-ignore|noqa|type:[[:space:]]*ignore|pyright:[[:space:]]*ignore"
    r"|shellcheck|eslint-disable|@ts-ignore|@ts-expect-error|stylelint-disable"
    r"|vale[[:space:]]+off|vale[[:space:]]+[A-Za-z0-9._-]+[[:space:]]*=[[:space:]]*NO"
    r"|token-check:[[:space:]]*allow|buildifier:[[:space:]]*disable"
    r"|gitleaks:[[:space:]]*allow|rumdl-disable|markdownlint-disable"
    r"|yamllint[[:space:]]+disable|ryl[[:space:]]+(format-)?(disable|ignore)"
    r"|:?tombi|editorconfig-checker-disable"
)
NO_RULE = re.compile(
    r"(@ts-(?:ignore|expect-error)|token-check:\s*allow|gitleaks:\s*allow"
    r"|ryl\s+format-(?:disable|ignore)|editorconfig-checker-disable(?:-next-line|-line|-file)?)\b(.*)",
    re.IGNORECASE,
)
VALE_OFF = re.compile(r"vale\s+off\b(.*)", re.IGNORECASE)
TOMBI = re.compile(
    r":?tombi:?\s+(lint\.rules\.[\w-]+\.disabled|format\.disabled|schema\.strict)"
    r"\s*=\s*(true|false)\b(.*)",
    re.IGNORECASE,
)
_RULES = r"""
,|(?P<k>nolint)(?=$|[\s:]|//)(?::\s*(?P<r>(?:\w|-(?!-))+(?:[\s,]+(?:\w|-(?!-))+)*))?(?P<t>.*)
,|(?P<k>ast-grep-ignore)\b(?::\s*(?P<r>[\w.-]+(?:\s*,\s*[\w.-]+)*))?(?P<t>.*)
,|(?P<k>(?:(?:ruff|flake8):\s*)?noqa)\b(?::\s*(?P<r>(?:[a-z]+\d+|all)(?:\s*,\s*(?:[a-z]+\d+|all))*))?(?P<t>.*)
,|(?P<k>(?:type|pyright):\s*ignore)\b(?:\[\s*(?P<r>[^\]]*)\])?(?P<t>.*)
,|(?P<k>shellcheck)\b[^\n]*?\bdisable=(?P<r>[\w,-]*)(?P<t>.*)
,|(?P<k>(?:eslint|stylelint)-disable)(?:-next-line|-line)?\b(?:\s+(?P<r>[@\w][@\w/*-]*(?:\s*,\s*[@\w][@\w/*-]*)*))?(?P<t>.*)
,|(?P<k>buildifier:\s*disable)\b(?:=\s*(?P<r>[\w-]+(?:\s*,\s*[\w-]+)*))?(?P<t>.*)
,|(?P<k>vale)\s+(?P<r>[a-z0-9_.-]+)\s*=\s*no\b(?P<t>.*)
ws|(?P<k>(?:rumdl|markdownlint)-disable)(?:-next-line|-line|-file)?\b(?:\s+(?P<r>(?:md\d+|[a-z][a-z0-9-]*)(?:[\s,]+(?:md\d+|[a-z][a-z0-9-]*))*))?(?P<t>.*)
ws|(?P<k>(?:yamllint|ryl)\s+disable)(?:-line|-file)?\b(?:\s+(?P<r>(?:rule:)?[a-z][a-z0-9-]*(?:[\s,]+(?:rule:)?[a-z][a-z0-9-]*)*))?(?P<t>.*)
"""
DIRECTIVES = tuple(
    (sep, re.compile(pat, re.IGNORECASE))
    for ln in _RULES.strip().splitlines()
    for sep, pat in (ln.split("|", 1),)
)


class Suppression(NamedTuple):
    path: str
    line: int
    kind: str
    rules: tuple[str, ...]
    bare: bool
    reason: str
    count: int


def is_excluded(path: str) -> bool:
    return bool(EXCLUDED_PATH.search(path))


def _sup(
    where: tuple[str, int],
    kind: str,
    rules: tuple[str, ...],
    tail: str,
    *,
    bare: bool = False,
) -> Suppression:
    first = re.sub(r"\s*(?:-->|\*/\}|\*/)\s*$", "", tail.split("\n", 1)[0]).strip()
    reason = re.sub(r"^(?:--|//|#|:|-\s+)\s*", "", first).strip()
    return Suppression(*where, kind, rules, bare, reason, len(rules) or 1)


def classify_go_source(text: str) -> tuple[str, list[tuple[int, str]]] | None:
    code: list[str] = []
    comments: list[tuple[int, str]] = []
    end = 0
    for token in GO_TOKEN.finditer(text):
        start, value = token.start(), token[0]
        code.append(text[end:start])
        end = token.end()
        line = text.count("\n", 0, start) + 1
        if value.startswith("//"):
            if (
                GO_GENERATED.fullmatch(value)
                and (start == 0 or text[start - 1] == "\n")
                and not any(part.strip() for part in code)
            ):
                return None
            comments.append((line, value[2:]))
        elif value.startswith("/*"):
            code.append("\n" * value.count("\n"))
            comments.append((line, value[2:-2]))
        else:
            code.append(value)
    code.append(text[end:])
    return "".join(code), comments


def _extract_comments(path: str, content: bytes) -> list[tuple[int, str]]:
    text = content.decode("utf-8-sig", errors="replace").replace("\r\n", "\n")
    lower = path.lower()
    if not lower.endswith(".go") and any(
        GENERATED_HEADER.search(ln)
        for ln in text.split("\n", GEN_SCAN_LINES)[:GEN_SCAN_LINES]
    ):
        return []
    comments: list[tuple[int, str]] = []
    if lower.endswith(".go"):
        c = classify_go_source(text)
        comments = [] if c is None else c[1]
    elif lower.endswith(".py"):
        try:
            data = BytesIO(content.replace(b"\r\n", b"\n").replace(b"\r", b"\n"))
            comments = [
                (t.start[0], t.string[1:])
                for t in tokenize.tokenize(data.readline)
                if t.type == tokenize.COMMENT
            ]
        except tokenize.TokenError, IndentationError, UnicodeDecodeError:
            comments = []
    elif MD_EXT.search(path):
        kept: list[str] = []
        fence: str | None = None
        for ln in text.split("\n"):
            if lower.endswith((".md", ".mdx")) and (m := MD_FENCE.match(ln)):
                fence = None if fence == m[1] else (fence or m[1])
                kept.append("")
            else:
                kept.append("" if fence else ln)
        joined = "\n".join(kept)
        comments = [
            (joined.count("\n", 0, m.start()) + 1, m[1] or m[2])
            for m in MD_COMMENT.finditer(joined)
        ]
    elif C_EXT.search(path):
        for m in TOKEN.finditer(text):
            v = m[0]
            if v.startswith(("//", "/*", "<!--")):
                body = (
                    v[2:]
                    if v.startswith("//")
                    else v[4:-3]
                    if v.startswith("<!--")
                    else v[2:-2]
                )
                comments.append((text.count("\n", 0, m.start()) + 1, body))
    elif HASH_PATH.search(path) or text.startswith("#!"):
        comments = [
            (n, m[1].lstrip()[1:])
            for n, ln in enumerate(text.split("\n"), 1)
            for m in HASH_COMMENT.finditer(ln)
            if m[1]
        ]
    return comments


def _parse_comment(path: str, line: int, body: str) -> Suppression | None:
    stripped, where = body.split("\n", 1)[0].strip(), (path, line)
    if m := TOMBI.match(stripped):
        key, val = m[1].lower(), m[2].lower()
        disables = (key.endswith(".disabled") and val == "true") or (
            key == "schema.strict" and val == "false"
        )
        return _sup(where, "tombi", (key,), m[3]) if disables else None
    if m := VALE_OFF.match(stripped):
        return _sup(where, "vale off", (), m[1], bare=True)
    if m := NO_RULE.match(stripped):
        return _sup(where, re.sub(r"\s+", " ", m[1].lower()), (), m[2])
    for sep, pattern in DIRECTIVES:
        if m := pattern.match(stripped):
            kind = re.sub(r"\s+", " ", m["k"].lower())
            kind = "noqa" if kind.endswith("noqa") else kind
            raw = m["r"] or ""
            parts = re.split(r"[\s,]+", raw.strip()) if sep == "ws" else raw.split(",")
            rules = tuple(
                sorted(
                    {
                        p.strip().lower().removeprefix("rule:")
                        for p in parts
                        if p.strip()
                    }
                )
            )
            return _sup(where, kind, rules, m["t"], bare=not rules)
    return None


def _batch_read(root: Path, revision: str, paths: list[str]) -> dict[str, bytes]:
    if not paths:
        return {}
    raw = git_output(
        root,
        "cat-file",
        "--batch",
        input_bytes="".join(f"{revision}:{p}\n" for p in paths).encode(),
    )
    blobs: dict[str, bytes] = {}
    pos = 0
    for path in paths:
        end = raw.index(b"\n", pos)
        header, pos = raw[pos:end].split(), end + 1
        if len(header) >= SHOWN_LIMIT and header[1] == b"blob":
            size = int(header[2])
            blobs[path], pos = raw[pos : pos + size], pos + size + 1
    return blobs


def scan_suppressions(root: Path, revision: str) -> list[Suppression]:
    try:
        out = git_output(
            root,
            "grep",
            "-I",
            "-i",
            "-z",
            "-l",
            "-E",
            GREP_PATTERN,
            revision,
            "--",
            ":!vendor",
            ":!third_party",
        )
    except GitError as error:
        if error.returncode == 1:
            return []
        raise
    prefix = f"{revision}:"
    paths = [
        p
        for raw in out.split(b"\0")
        if raw and not is_excluded(p := os.fsdecode(raw).removeprefix(prefix))
    ]
    return [
        s
        for path, data in _batch_read(root, revision, paths).items()
        for ln, body in _extract_comments(path, data)
        if (s := _parse_comment(path, ln, body))
    ]


def _norm_reason(reason: str) -> str:
    return " ".join(m[0].lower() for m in WORD.finditer(reason))


def _check_new(
    base_items: list[Suppression], head_items: list[Suppression]
) -> tuple[list[Suppression], list[str]]:
    exact = Counter((s.kind, s.rules, s.bare, s.reason) for s in base_items)
    by_path = Counter((s.path, s.kind, s.rules, s.bare, s.reason) for s in base_items)
    pending: list[Suppression] = []
    for s in head_items:
        k = (s.kind, s.rules, s.bare, s.reason)
        if by_path[s.path, *k] > 0:
            by_path[s.path, *k] -= 1
            exact[k] -= 1
        else:
            pending.append(s)
    new = [
        s
        for s in pending
        if not (
            exact[k := (s.kind, s.rules, s.bare, s.reason)] > 0
            and (exact.subtract([k]) or True)
        )
    ]
    counts = Counter(n for s in head_items if (n := _norm_reason(s.reason)))
    problems: list[str] = []
    for s in new:
        label, words = f"{s.path}:{s.line} {s.kind}", len(WORD.findall(s.reason))
        if s.bare:
            problems.append(f"{label} (missing linter name)")
        elif words < MIN_WORDS or words > MAX_WORDS:
            problems.append(f"{label} (reason has {words} words, need 5-12)")
        elif POINTER.search(s.reason):
            problems.append(f"{label} (reason points elsewhere)")
        elif counts[_norm_reason(s.reason)] > 1:
            problems.append(f"{label} (duplicate reason)")
    return new, problems


def check_suppressions(root: Path, base: str, head: str) -> list[str]:
    base_items, head_items = (
        scan_suppressions(root, base),
        scan_suppressions(root, head),
    )
    base_total, head_total = (
        sum(s.count for s in base_items),
        sum(s.count for s in head_items),
    )
    new_items, problems = _check_new(base_items, head_items)
    if head_total <= base_total and not problems:
        return []
    lines = (
        [f"suppressions grew from {base_total} to {head_total} (one in, one out)"]
        if head_total > base_total
        else []
    )
    entries = problems or [f"{s.path}:{s.line} {s.kind}" for s in new_items]
    extra = (
        f" (+{len(entries) - SHOWN_LIMIT} more)" if len(entries) > SHOWN_LIMIT else ""
    )
    if entries:
        lines.append(f"new: {'; '.join(entries[:SHOWN_LIMIT])}{extra}")
    return [
        *lines,
        "fix the code first instead of switching off the check",
        "if really needed, remove an old exception and give a unique 5-12 word reason",
        "if a linter rule does not fit our code, change its setting in its own PR",
    ]


def _go_code_lines(content: bytes) -> int | None:
    classified = classify_go_source(
        content.decode("utf-8-sig", errors="replace").replace("\r\n", "\n")
    )
    return (
        None
        if classified is None
        else sum(1 for ln in classified[0].split("\n") if ln.strip())
    )


def check_go_lengths(root: Path, base: str, head: str) -> list[str]:
    changed = [
        p
        for raw in git_output(
            root, "diff", "--name-only", "--diff-filter=AM", "-z", base, head
        ).split(b"\0")
        if raw and (p := os.fsdecode(raw)).endswith(".go") and not is_excluded(p)
    ]
    if not changed:
        return []
    base_blobs, head_blobs = (
        _batch_read(root, base, changed),
        _batch_read(root, head, changed),
    )
    errors: list[str] = []
    for path in sorted(changed):
        if (
            path not in head_blobs
            or (lines := _go_code_lines(head_blobs[path])) is None
        ):
            continue
        limit = GO_TEST_LIMIT if path.endswith("_test.go") else GO_MODULE_LIMIT
        ceiling = max(
            limit, (_go_code_lines(base_blobs[path]) if path in base_blobs else 0) or 0
        )
        if lines > ceiling:
            errors.append(f"{path}: {lines} code lines (ceiling {ceiling})")
    return errors


def added_draft(root: Path, base: str, head: str) -> list[str]:
    added = git_output(
        root,
        "diff",
        "--name-only",
        "--diff-filter=A",
        "-z",
        base,
        head,
        "--",
        IGNORED_DRAFT,
    )
    return [f"{IGNORED_DRAFT}: ignored draft file added"] if added else []


def check(root: Path, base: str, head: str) -> list[str]:
    base = git_output(root, "merge-base", "--", base, head).decode().strip()
    return (
        added_draft(root, base, head)
        + check_instruction_budgets(root, base, head)
        + check_go_lengths(root, base, head)
        + check_suppressions(root, base, head)
    )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("revisions", nargs=2, metavar=("base", "head"))
    base, head = parser.parse_args().revisions
    root = Path(os.environ.get("BUILD_WORKSPACE_DIRECTORY", "."))
    try:
        errors = check(root, base, head)
    except (GitError, KeyError, ValueError) as error:
        sys.stderr.write(f"lint_baselines: {error}\n")
        return 2
    for error in errors:
        sys.stderr.write(f"lint_baselines: {error}\n")
    return int(bool(errors))
