# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Reject growing lint allowances, and settings that change beside other files."""

import argparse
import json
import os
import re
import sys
import tokenize
import tomllib
from collections import Counter
from io import BytesIO
from pathlib import Path, PurePosixPath
from typing import NamedTuple, cast

from lint.private.git_read import GitError, git_output
from lint.private.instruction_budgets import check_instruction_budgets

IGNORED_DRAFT = ".github/PULL_REQUEST_DRAFT.md"
GO_MODULE_LIMIT, GO_TEST_LIMIT, MIN_WORDS, MAX_WORDS = 400, 800, 5, 12
SHOWN_LIMIT, GEN_SCAN_LINES = 3, 10
LONG_LINE = 30  # a line of code this long says enough without its file's name
GO_GENERATED = re.compile(r"// Code generated .* DO NOT EDIT\.")
GENERATED_HEADER = re.compile(r"(?:Code|Auto)generated .* DO NOT EDIT", re.IGNORECASE)
GO_TOKEN = re.compile(
    r"""//[^\n]*|/\*[\s\S]*?\*/|`[^`]*`|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'"""
)
TOKEN = re.compile(
    r"""//+([^\n]*)|/\*([\s\S]*?)\*/|<!--([\s\S]*?)-->|`(?:\\.|[^`\\])*`"""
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
    r"""(?:"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*')|(?:^|[ \t])#([^\n]*)""",
    re.MULTILINE,
)
POINTER = re.compile(
    r"\b(?:(?:as|see|like)\s+(?:above|below)|same\s+(?:as|reason|here)|ditto|idem|likewise)\b",
    re.IGNORECASE,
)
WORD = re.compile(r"[A-Za-z0-9]+(?:'[A-Za-z0-9]+)?")
# The new tree of RFC 0018, with its programs in cmd/NAME-next and
# cmd/afakt-entrypoint and their tests in test/e2e/NAME-next. Until the switch, it
# may hold one copy of each comment of the old code, and new comments on code that
# moved there. The switch removes both rules: tbhb-dev/afakt#3013.
NEW_TREE = re.compile(
    r"^(?:internal/(?:modules|platform|httpapi|guestclient)|sdk"
    r"|cmd/(?:[^/]+-next|afakt-entrypoint)|test/e2e/[^/]+-next)/"
)
# The PDK and docs package copies share the one-copy allowance. Remove each
# added path here with the pull request that deletes its original packages.
PACKAGE_COPIES = re.compile(r"^(?:pdk/go|docs/packages)/")
# The name that a Go file gives an imported package: an alias, or the path's end.
GO_IMPORT = re.compile(
    r'^[ \t]*(?:import[ \t]+)?(?:(\w+)[ \t]+)?"(?:[\w.~-]+/)*?([\w-]+)(?:[./]v\d+)?"'
    r"[ \t]*(?://.*)?$",
    re.MULTILINE,
)
QUALIFIER = re.compile(r"(?<![\w.])([A-Za-z_]\w*)\.(?=[A-Z])")
C_EXT = re.compile(
    r"\.(?:[jt]sx?|m[jt]s|c[jt]s|s?css|astro|jsonc|c|cc|cpp|h|rs|java)$", re.IGNORECASE
)
MD_EXT = re.compile(r"\.(?:mdx?|html?|xml)$", re.IGNORECASE)
HASH_PATH = re.compile(
    r"(?:^|/)(?:BUILD(?:\.bazel)?|WORKSPACE|Makefile|Dockerfile)$"
    r"|\.(?:sh|bash|zsh|bats|ya?ml|toml|bzl|ini|cfg|mk|bazelrc|env)(?:\.tpl)?$",
    re.IGNORECASE,
)


# The same leading patterns drive the Git prefilter and the comment parser.
# Keep them compatible with both Python regexes and POSIX ERE after conversion.
class Directive(NamedTuple):
    kind: str
    start: str
    rest: str = r"\b"
    separator: str | None = r"\s*,\s*"
    reason_above: bool = False


RULE_ID = r"[\w@*][\w./@*-]*"
COMMA_IDS = rf"{RULE_ID}(?:\s*,\s*{RULE_ID})*"
BRACKETED = rf"(?!-)\b(?:\[\s*(?P<rules>{COMMA_IDS})?\s*\])?"
AFTER_COLON = rf"\b(?::\s*(?P<rules>{COMMA_IDS}))?"
AFTER_EQUALS = rf"\b(?:\s*=\s*(?P<rules>{COMMA_IDS}))?"
AFTER_SPACE = rf"\b(?:\s+(?P<rules>{COMMA_IDS}))?"
WORD_ID = r"[\w*][\w.*'-]*"
RULE_WORDS = rf"\b(?:\s+(?P<rules>{WORD_ID}(?:[\s,]+{WORD_ID})*))?"
YAML_RULES = r"\b(?:\s+(?P<rules>rule:[\w-]+(?:\s+rule:[\w-]+)*))?"
WORD_IDS = r"[\s,]+"
ALL_RULES = r"\b(?P<rules>)"
CSPELL = r"(?:cspell|spell-?checker):\s*"
SECURITY_ID = r"(?:[bg]\d{3}|[a-z]\w*_\w+|exec|trojansource)"
COMMENT_START = r"(?:^[ \t]*\*?[ \t]*#?[ \t]*|(?:#|//+)[ \t]*)"
# Add a new spelling as one Directive(...) line in DIRECTIVES below.
DIRECTIVES = (
    Directive("nolint", "nolint", AFTER_COLON),
    Directive("exhaustive:ignore", r"exhaustive:\s*ignore"),
    Directive("revive:disable", r"revive:\s*disable(?:-next-line|-line)?", AFTER_COLON),
    Directive("lint:ignore", r"lint:\s*ignore", AFTER_SPACE),
    Directive("coverage:ignore", r"coverage:\s*ignore"),
    Directive("ast-grep-ignore", "ast-grep-ignore", AFTER_COLON),
    Directive(
        "noqa",
        r"(?:(?:ruff|flake8):\s*)?noqa",
        r"\b(?:\s*:\s*(?P<rules>(?:[a-z]+\d+|all)(?:\s*,\s*(?:[a-z]+\d+|all))*))?",
    ),
    Directive(
        "nosec",
        r"nosec|gosec:\s*disable",
        rf"\b:?(?:\s*(?P<rules>{SECURITY_ID}(?:[\s,]+{SECURITY_ID})*))?",
        WORD_IDS,
    ),
    Directive("type: ignore", r"type:\s*ignore", BRACKETED),
    Directive("pyright: ignore", r"pyright:\s*ignore", BRACKETED),
    Directive("pyrefly: ignore", r"pyrefly:\s*ignore", BRACKETED),
    Directive(
        "pyrefly: ignore-errors", r"(?:pyrefly|mypy):\s*ignore-errors", BRACKETED
    ),
    Directive("pyre-ignore", r"pyre-(?:ignore(?:-all-errors)?|fixme)", BRACKETED),
    Directive("zizmor: ignore", r"zizmor:\s*ignore", BRACKETED),
    Directive("ruff: ignore", r"ruff:\s*ignore", BRACKETED),
    Directive("ruff: file-ignore", r"ruff:\s*file-ignore", BRACKETED),
    Directive("ruff: disable", r"ruff:\s*disable", BRACKETED),
    Directive("deptry: ignore", r"deptry:\s*ignore", BRACKETED),
    Directive(
        "pylint: disable", r"pylint:\s*(?:disable(?:-next)?|skip-file)", AFTER_EQUALS
    ),
    Directive("complexipy: ignore", r"complexipy:\s*ignore"),
    Directive("ruff: fmt", r"fmt:\s*(?:off|skip)|yapf:\s*disable"),
    Directive(
        "shellcheck", r"shellcheck\s+", rf"[^#]*?\bdisable\s*=\s*(?P<rules>{COMMA_IDS})"
    ),
    Directive("eslint-disable", r"eslint-disable(?:-next-line|-line)?", AFTER_SPACE),
    Directive(
        "stylelint-disable", r"stylelint-disable(?:-next-line|-line)?", AFTER_SPACE
    ),
    Directive(
        "biome-ignore",
        r"biome-ignore(?:-all|-start)?",
        r"(?!-)\b\s+(?P<rules>[^:]+):",
        r"\s+",
    ),
    Directive("@ts-ignore", "@ts-ignore"),
    Directive("@ts-expect-error", "@ts-expect-error"),
    Directive("@ts-nocheck", "@ts-nocheck"),
    Directive("knip annotation", r"@(?:public|beta|alias)"),
    Directive("cspell:disable", CSPELL + r"disable(?:-next-line|-line)?"),
    Directive(
        "cspell:ignore",
        CSPELL + "(?:ignore|words)",
        RULE_WORDS,
        WORD_IDS,
        reason_above=True,
    ),
    Directive(
        "cspell:ignoreRegExp",
        CSPELL + "ignoreRegExp",
        r"\b\s*(?P<rules>.+)",
        None,
        reason_above=True,
    ),
    Directive("cspell:enableCompoundWords", CSPELL + "enableCompoundWords"),
    Directive("buildifier: disable", r"buildifier:\s*disable", AFTER_EQUALS),
    Directive("vale off", r"vale\s+off", ALL_RULES, reason_above=True),
    Directive(
        "vale",
        r"vale\s+",
        r"(?P<rules>[\w.-]+(?:\[[^\]]+\])?)\s*=\s*no\b",
        None,
        reason_above=True,
    ),
    Directive("vale styles", r"vale\s+styles?\s*", r"=(?P<rules>)", reason_above=True),
    Directive("token-check: allow", r"token-check:\s*allow"),
    Directive("gitleaks: allow", r"gitleaks:\s*allow"),
    Directive(
        "rumdl-disable",
        r"rumdl-disable(?:-next-line|-line|-file)?",
        RULE_WORDS,
        WORD_IDS,
    ),
    Directive(
        "markdownlint-disable",
        r"markdownlint-disable(?:-next-line|-line|-file)?",
        RULE_WORDS,
        WORD_IDS,
    ),
    Directive("prettier-ignore", "prettier-ignore", r"(?!-)\b"),
    Directive(
        "yamllint disable",
        r"yamllint\s+disable(?:-line|-file)?",
        YAML_RULES,
        WORD_IDS,
        reason_above=True,
    ),
    Directive(
        "ryl disable",
        r"ryl\s+disable(?:-line|-file)?",
        YAML_RULES,
        WORD_IDS,
        reason_above=True,
    ),
    Directive("ryl format-disable", r"ryl\s+format-disable", reason_above=True),
    Directive("ryl format-ignore", r"ryl\s+format-ignore", reason_above=True),
    Directive(
        "tombi",
        r":?tombi:?\s+",
        r"(?P<rules>(?:lint|format)(?:\.rules\.[\w-]+)?\.disabled)\s*=\s*true\b",
        reason_above=True,
    ),
    Directive(
        "tombi",
        r":?tombi:?\s+",
        r"(?P<rules>schema\.strict)\s*=\s*false\b",
        reason_above=True,
    ),
    Directive(
        "editorconfig-checker-disable",
        r"editorconfig-checker-disable(?:-next-line|-line|-file)?",
    ),
)
CONFIG_START = r"eslint|(?:rumdl|markdownlint)-configure-file"
CONFIG_COMMENT = re.compile(
    rf"^\s*\*?\s*(?P<kind>{CONFIG_START})\s+(?P<settings>[\s\S]+)"
)
ESLINT_TOKEN = re.compile(r"""(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')|[\[\]{},]""")
ESLINT_OFF = re.compile(
    rf"""^\s*["']?({RULE_ID})["']?\s*:\s*(?:\[\s*)?(?:0\b|["']off["']|off\b)"""
)
DIRECTIVE_STARTS = "|".join(d.start for d in DIRECTIVES)
GREP_PATTERN = (
    (DIRECTIVE_STARTS + "|" + CONFIG_START)
    .replace("(?:", "(")
    .replace(r"\s", "[[:space:]]")
)
DIRECTIVE_CANDIDATE = re.compile(DIRECTIVE_STARTS, re.IGNORECASE)
DIRECTIVE_PATTERNS = tuple(
    (d, re.compile(rf"{COMMENT_START}(?:{d.start}){d.rest}", re.IGNORECASE))
    for d in DIRECTIVES
)


class Comment(NamedTuple):
    line: int
    body: str
    standalone: bool = False


class Suppression(NamedTuple):
    path: str
    line: int
    kind: str
    rules: tuple[str, ...]
    bare: bool
    reason: str
    count: int
    code: str = ""  # the line of code that it's about, without spaces


Key = tuple[str, tuple[str, ...], bool, str]


def _key(s: Suppression) -> Key:
    return (s.kind, s.rules, s.bare, s.reason)


def _place(s: Suppression) -> tuple[str, Key, str]:
    return (s.path, _key(s), s.code)


def is_excluded(path: str) -> bool:
    return bool(EXCLUDED_PATH.search(path))


def classify_go_source(text: str) -> tuple[str, list[Comment]] | None:
    code: list[str] = []
    comments: list[Comment] = []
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
            comments.append(
                Comment(line, value.lstrip("/"), _own_line(text, start, end))
            )
        elif value.startswith("/*"):
            code.append("\n" * value.count("\n"))
            comments.append(Comment(line, value[2:-2], _own_line(text, start, end)))
        else:
            code.append(value)
    code.append(text[end:])
    return "".join(code), comments


def _own_line(text: str, start: int, end: int) -> bool:
    line_start = text.rfind("\n", 0, start) + 1
    line_end = text.find("\n", end)
    after = text[end : None if line_end == -1 else line_end]
    return not text[line_start:start].strip() and not after.strip()


def _python_comments(content: bytes) -> list[Comment]:
    data = BytesIO(content.replace(b"\r\n", b"\n").replace(b"\r", b"\n"))
    try:
        return [
            Comment(t.start[0], t.string[1:], not t.line[: t.start[1]].strip())
            for t in tokenize.tokenize(data.readline)
            if t.type == tokenize.COMMENT
        ]
    except tokenize.TokenError, IndentationError, UnicodeDecodeError:
        return []


def _without_fences(text: str) -> str:
    kept: list[str] = []
    fence: str | None = None
    for line in text.split("\n"):
        if match := MD_FENCE.match(line):
            fence = None if fence == match[1] else (fence or match[1])
            kept.append("")
        else:
            kept.append("" if fence else line)
    return "\n".join(kept)


def _matched_comments(text: str, pattern: re.Pattern[str]) -> list[Comment]:
    return [
        Comment(text.count("\n", 0, m.start()) + 1, body, _own_line(text, *m.span()))
        for m in pattern.finditer(text)
        if (body := next((part for part in m.groups() if part is not None), None))
        is not None
    ]


def _extract_comments(path: str, content: bytes) -> list[Comment]:
    text = content.decode("utf-8-sig", errors="replace").replace("\r\n", "\n")
    lower = path.lower()
    if lower.endswith(".go"):
        go = classify_go_source(text)
        return [] if go is None else go[1]
    if any(
        GENERATED_HEADER.search(line)
        for line in text.split("\n", GEN_SCAN_LINES)[:GEN_SCAN_LINES]
    ):
        return []
    if lower.endswith((".py", ".pyi")):
        return _python_comments(content)
    if MD_EXT.search(path):
        return _matched_comments(
            _without_fences(text) if lower.endswith((".md", ".mdx")) else text,
            MD_COMMENT,
        )
    if C_EXT.search(path):
        return _matched_comments(text, TOKEN)
    return (
        _matched_comments(text, HASH_COMMENT)
        if HASH_PATH.search(path) or text.startswith("#!")
        else []
    )


def _code_lines(path: str, content: bytes, comments: list[Comment]) -> list[str]:
    """Give the file's lines without comments, spaces, and names of Go packages.

    Code that moved to another package then has the same lines there.
    """
    text = content.decode("utf-8-sig", errors="replace").replace("\r\n", "\n")
    lower = path.lower()
    if lower.endswith((".py", ".pyi")):
        text = text.replace("\r", "\n")
    packages = (
        {alias or name for alias, name in GO_IMPORT.findall(text)}
        if lower.endswith(".go")
        else set[str]()
    )
    lines = text.split("\n")
    for comment in comments:
        first, last = comment.line - 1, comment.line + comment.body.count("\n")
        if comment.standalone:
            lines[first:last] = [""] * (last - first)
            continue
        line, body = lines[first], comment.body.split("\n")[0]
        if body and (start := line.rfind(body)) >= 0:
            line = line[:start]
        lines[first] = line.rstrip("#/*<!- \t")
    return [
        "".join(QUALIFIER.sub(lambda m: "" if m[1] in packages else m[0], line).split())
        for line in lines
    ]


def _lines_of_code(path: str, content: bytes, comments: list[Comment]) -> list[str]:
    """Give each comment's line of code: the one it follows, or else the next one."""
    lines = _code_lines(path, content, comments)
    found: list[str] = []
    for comment in comments:
        start = comment.line - 1
        if comment.standalone:
            start += comment.body.count("\n") + 1
        found.append(next((line for line in lines[start:] if line), ""))
    return found


def _directive_matches(line: str) -> list[tuple[re.Match[str], Directive]]:
    if not DIRECTIVE_CANDIDATE.search(line):
        return []
    return sorted(
        (
            (match, d)
            for d, pattern in DIRECTIVE_PATTERNS
            for match in pattern.finditer(line)
        ),
        key=lambda pair: pair[0].start(),
    )


def _parse_line(path: str, number: int, line: str, above: str) -> list[Suppression]:
    matches = _directive_matches(line)
    boundaries = [match.start() for match, _ in matches] + [len(line)]
    return [
        _suppression((path, number), directive, match, line[match.end() : end], above)
        for (match, directive), end in zip(matches, boundaries[1:], strict=True)
    ]


def _suppression(
    where: tuple[str, int],
    directive: Directive,
    match: re.Match[str],
    tail: str,
    above: str,
) -> Suppression:
    raw = match.groupdict().get("rules") or ""
    parts = re.split(directive.separator, raw) if directive.separator else [raw]
    rules = tuple(
        sorted(
            {
                part.strip().lower().removeprefix("rule:")
                for part in parts
                if part.strip()
            }
        )
    )
    reason = (
        above
        if directive.reason_above
        else re.sub(r"^(?:--|//|#|:|;|-\s+)\s*", "", tail.strip())
    )
    return Suppression(
        *where,
        directive.kind,
        rules,
        "rules" in match.re.groupindex and not rules,
        reason,
        len(rules) or 1,
    )


def _eslint_sections(settings: str) -> list[str]:
    sections: list[str] = []
    start = depth = 0
    for token in ESLINT_TOKEN.finditer(settings):
        match token[0]:
            case "[" | "{":
                depth += 1
            case "]" | "}":
                depth -= 1
            case "," if depth == 0:
                sections.append(settings[start : token.start()])
                start = token.end()
            case _:
                continue
    return [*sections, settings[start:]]


def _disabled_rules(kind: str, settings: str) -> tuple[str, ...]:
    if kind == "eslint":
        return tuple(
            sorted(
                {
                    match[1]
                    for section in _eslint_sections(settings)
                    if (match := ESLINT_OFF.match(section))
                }
            )
        )
    try:
        value: object = json.loads(settings)
    except ValueError:
        return ()
    if not isinstance(value, dict):
        return ()
    return tuple(
        sorted(
            key.lower()
            for key, setting in cast("dict[str, object]", value).items()
            if setting is False
        )
    )


def _scan_file(path: str, content: bytes) -> list[Suppression]:
    items: list[Suppression] = []
    reasons: dict[int, str] = {}
    comments = _extract_comments(path, content)
    codes = _lines_of_code(path, content, comments)
    for comment, code in zip(comments, codes, strict=True):
        if config := CONFIG_COMMENT.match(comment.body):
            kind = config["kind"].strip()
            if rules := _disabled_rules(kind, config["settings"]):
                above = reasons.get(comment.line - 1, "")
                number = comment.line + comment.body.count(
                    "\n", 0, config.start("kind")
                )
                items.append(
                    Suppression(
                        path,
                        number,
                        kind,
                        rules,
                        bare=False,
                        reason=above,
                        count=len(rules),
                        code=code,
                    )
                )
            continue
        lines = comment.body.split("\n")
        for offset, body in enumerate(lines):
            number = comment.line + offset
            found = _parse_line(path, number, body, reasons.get(number - 1, ""))
            items.extend(s._replace(code=code) for s in found)
            if not found and comment.standalone and len(lines) == 1:
                reasons[number] = body.strip()
    return items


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
        for s in _scan_file(path, data)
    ]


def _norm_reason(reason: str) -> str:
    return " ".join(m[0].lower() for m in WORD.finditer(reason))


def _take(
    items: list[Suppression], first: list[Suppression], quota: Counter[Key]
) -> list[Suppression]:
    """Leave up to `quota` of each key out of `items`, those in `first` first."""
    taken: Counter[Suppression] = Counter()
    for s in first:
        if quota[_key(s)] > 0:
            quota[_key(s)] -= 1
            taken[s] += 1
    kept: list[Suppression] = []
    for s in items:
        if taken[s] > 0:
            taken[s] -= 1
        else:
            kept.append(s)
    return kept


def _without_copies(
    base: list[Suppression], head: list[Suppression], destinations: re.Pattern[str]
) -> tuple[list[Suppression], list[Suppression]]:
    """Leave the copies in the new tree out of both sides, so that they don't count.

    A comment that's new in the new tree is a copy when the old code of the base
    has one with its key and its line of code. Each old comment covers one copy.
    A copy that the base has stays one while the old code has its key, even if a
    line of code changes. So the switch can delete the old code, and a copy that
    goes again makes no room for another comment. An old comment that the change
    takes out may have moved, so it takes a copy of its key away.
    Remove this when the last copy allowance ends.
    """
    old_base, new_base, old_head, new_head = (
        [s for s in items if bool(destinations.match(s.path)) is new]
        for items, new in ((base, False), (base, True), (head, False), (head, True))
    )
    before, after = Counter(map(_key, old_base)), Counter(map(_key, old_head))
    had = before & Counter(map(_key, new_base))
    # The old comments with their lines that no copy in the base stands for.
    free = Counter((_key(s), s.code) for s in old_base) - Counter(
        (_key(s), s.code) for s in new_base
    )
    written = Counter(map(_place, new_head)) - Counter(map(_place, new_base))
    same: list[Suppression] = []
    copied: list[Suppression] = []
    other: list[Suppression] = []
    for s in new_head:
        place, line = _place(s), (_key(s), s.code)
        if written[place] <= 0:
            same.append(s)
            continue
        written[place] -= 1
        if free[line] > 0:
            free[line] -= 1
            copied.append(s)
        else:
            other.append(s)
    quota = (had + Counter(map(_key, copied)) - (before - after)) & after
    return (
        _take(base, new_base, had),
        _take(head, [*same, *copied, *other], quota),
    )


def _package_sources(
    items: list[Suppression], kept: list[Suppression]
) -> list[Suppression]:
    """Count an RFC copy and its matching original as one package source.

    The package moves also copy code that is already in the RFC tree. A copied
    suppression in that tree covers one package copy, even if it and its own
    original both exist.
    """
    sources = kept.copy()
    legacy = Counter((_key(s), s.code) for s in kept if not NEW_TREE.match(s.path))
    for s in (Counter(items) - Counter(kept)).elements():
        line = (_key(s), s.code)
        if legacy[line] > 0:
            legacy[line] -= 1
        else:
            sources.append(s)
    return sources


def _slot(path: str, code: str) -> tuple[str, str]:
    """Say which files of the old code count for a line of code in `path`.

    A short line needs a file of the same name. A long one may be in any file with
    the same extension, because some files got another name.
    """
    file = PurePosixPath(path)
    return (file.suffix if file.suffix and len(code) >= LONG_LINE else file.name, code)


def _old_lines(
    root: Path, revision: str, items: list[Suppression]
) -> Counter[tuple[str, str]]:
    """Count the old code's lines in the kinds of files that `items` are in."""
    suffixes = {PurePosixPath(s.path).suffix for s in items}
    if not suffixes:
        return Counter()
    tree = git_output(root, "ls-tree", "-r", "-z", "--name-only", revision)
    paths = [
        path
        for raw in tree.split(b"\0")
        if raw
        and PurePosixPath(path := os.fsdecode(raw)).suffix in suffixes
        and not (
            NEW_TREE.match(path) or PACKAGE_COPIES.match(path) or is_excluded(path)
        )
    ]
    return Counter(
        _slot(path, line)
        for path, data in _batch_read(root, revision, paths).items()
        for line in _code_lines(path, data, _extract_comments(path, data))
        if line
    )


def _cover(
    items: list[Suppression], free: Counter[tuple[str, str]]
) -> list[Suppression]:
    """Give the comments of `items` that a free line of the old code covers."""
    covered: list[Suppression] = []
    for s in items:
        if free[slot := _slot(s.path, s.code)] > 0:
            free[slot] -= 1
            covered.append(s)
    return covered


def _cover_copies(copies: list[Suppression], free: Counter[tuple[str, str]]) -> None:
    """Take a line of the old code for each copy, from another file name if need be."""
    covered = Counter(_cover(copies, free))
    rest = list((Counter(copies) - covered).elements())
    codes = {s.code for s in rest}
    others: dict[tuple[str, str], list[tuple[str, str]]] = {}
    for slot in free:
        if slot[1] in codes:
            kind = (PurePosixPath(slot[0]).suffix, slot[1])
            others.setdefault(kind, []).append(slot)
    for s in rest:
        slots = others.get((PurePosixPath(s.path).suffix, s.code), [])
        if slot := next((slot for slot in slots if free[slot] > 0), None):
            free[slot] -= 1


def _moved(
    lines: Counter[tuple[str, str]],
    scanned: tuple[list[Suppression], list[Suppression]],
    kept: tuple[list[Suppression], list[Suppression]],
) -> tuple[Counter[Suppression], Counter[Suppression]]:
    """Find the comments of the base and the head that are on moved code.

    They don't count, but a new one still needs its own reason. `lines` are the old
    code's lines of the base, and `kept` is what `_without_copies` left of
    `scanned`. Each old line covers one comment of the new tree, copies included,
    so a line that's in the new tree once more than in the old one counts.
    A comment that the base counts goes on counting, so that one that goes makes
    no room. One with the key of a removed old comment counts, because it may be
    that comment. Remove this with tbhb-dev/afakt#3013.
    """
    new_base, new_head = (
        [s for s in kept[i] if NEW_TREE.match(s.path)] for i in (0, 1)
    )
    free_base, free_head = Counter(lines), Counter(lines)
    for free, all_items, left in zip(
        (free_base, free_head), scanned, kept, strict=True
    ):
        _cover_copies(list((Counter(all_items) - Counter(left)).elements()), free)
    covered = _cover(new_base, free_base)
    before, after = (
        Counter(_key(s) for s in items if not NEW_TREE.match(s.path))
        for items in scanned
    )
    removed = before - after
    had = Counter(map(_place, covered))
    written = Counter(map(_place, new_head)) - Counter(
        _place(s) for s in scanned[0] if NEW_TREE.match(s.path)
    )
    stayed: list[Suppression] = []
    added: list[Suppression] = []
    for s in new_head:
        place = _place(s)
        if had[place] > 0:
            had[place] -= 1
            stayed.append(s)
        elif written[place] > 0:
            written[place] -= 1
            added.append(s)
    eligible = [s for s in [*stayed, *added] if s.code and not removed[_key(s)]]
    return Counter(covered), Counter(_cover(eligible, free_head))


def _check_new(
    base_items: list[Suppression], head_items: list[Suppression]
) -> tuple[list[Suppression], list[str]]:
    exact = Counter(map(_key, base_items))
    by_path = Counter((s.path, *_key(s)) for s in base_items)
    pending: list[Suppression] = []
    for s in head_items:
        k = _key(s)
        if by_path[s.path, *k] > 0:
            by_path[s.path, *k] -= 1
            exact[k] -= 1
        else:
            pending.append(s)
    new = [
        s
        for s in pending
        if not (exact[k := _key(s)] > 0 and (exact.subtract([k]) or True))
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
    scanned = scan_suppressions(root, base), scan_suppressions(root, head)
    rfc_base, rfc_head = (
        [s for s in items if not PACKAGE_COPIES.match(s.path)] for items in scanned
    )
    rfc = rfc_base, rfc_head
    rfc_kept = _without_copies(rfc_base, rfc_head, NEW_TREE)
    in_new_tree = [s for items in rfc_kept for s in items if NEW_TREE.match(s.path)]
    moved = _moved(_old_lines(root, base, in_new_tree), rfc, rfc_kept)
    package_base, package_head = (
        _package_sources(items, kept)
        + [s for s in all_items if PACKAGE_COPIES.match(s.path)]
        for items, kept, all_items in zip(rfc, rfc_kept, scanned, strict=True)
    )
    packages = _without_copies(package_base, package_head, PACKAGE_COPIES)
    kept_base, kept_head = (
        rfc_items + [s for s in package_items if PACKAGE_COPIES.match(s.path)]
        for rfc_items, package_items in zip(rfc_kept, packages, strict=True)
    )
    kept = kept_base, kept_head
    counted_base, counted_head = (
        list((Counter(items) - out).elements())
        for items, out in zip(kept, moved, strict=True)
    )
    base_total, head_total = (
        sum(s.count for s in counted_base),
        sum(s.count for s in counted_head),
    )
    # Comments on moved code need a good reason too, but aren't listed as growth.
    _, problems = _check_new(*kept)
    new_items, _ = _check_new(counted_base, counted_head)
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


# The files that hold only settings of a linter, by name and by path. A file that
# changes beside code for good reasons isn't one: pyproject.toml, .go-arch-lint.yml,
# the lists of excused files, .vale/alerts.txt, and the word lists (Vale's
# accept.txt and reject.txt, and .cspell-words.txt). A word list changes along with
# the text that uses the new word. An entry can hide a finding for that word, so
# reviewers look at new entries, and the audit of each day reads their history.
SETTING_NAMES = (
    r"\.golangci[\w.-]*\.ya?ml",
    r"nogo_config\.json",
    r"[._]?vale\.ini",
    r"\.editorconfig",
    r"\.?ruff\.toml",
    r"\.?rumdl\.toml",
    r"\.ryl\.toml",
    r"\.?tombi\.toml",
    r"\.cspell\.jsonc",
    r"cspell\.config\.[cm]?js",
    r"\.gitleaks\.toml",
    r"\.editorconfig-checker\.json",
    r"zizmor\.yml",
    r"actionlint\.yaml",
    r"\.?biome\.jsonc?",
    r"tsconfig[\w.-]*\.json",
    r"sgconfig\.ya?ml",
    r"\.dependency-cruiser\.[cm]?js",
    r"REUSE\.toml",
    r"\.?pre-commit-config\.yaml",
    r"\.markdown-links\.toml",
    r"agent-instruction-budgets\.toml",
)
SETTING_PATHS = (
    r"(?:^|/)\.vale/.+\.ya?ml$",
    r"^rules/lint/gitleaks/[^/]+\.toml$",
    r"^rules/lint/ast_grep/rules/[^/]+/rules/[^/]+\.ya?ml$",
    r"^rules/typescript/tsconfig/[^/]+\.json$",
    r"^api/lint\.json$",
)
SETTINGS = re.compile(
    "|".join([f"(?:^|/)(?:{name})$" for name in SETTING_NAMES] + list(SETTING_PATHS))
)
# Copies of settings that lint checks read from a folder of test data. Bazel stages
# them from rules/testdata, which the fixture rule would skip.
ACTIVE_COPIES = re.compile(
    r"^rules/testdata/(?:\.cspell\.jsonc|\.vale\.ini|\.vale/.+\.ya?ml)$"
)
# The parts of this check, which the test target reads.
CHECK_FILES = re.compile(
    r"^rules/(?:lint/)?check_lint_baselines\.py$|^rules/lint/private/(?:git_read|instruction_budgets)\.py$"
    r"|^rules/lint/tests/test_check_lint_baselines\.py$|^ci/run/lint_baselines\.sh$"
)


def _fixture(path: str) -> bool:
    return is_excluded(path) or bool(re.search(r"(?:^|/)(?:tests|e2e)/", path))


GOLANGCI = re.compile(r"(?:^|/)\.golangci[\w.-]*\.ya?ml$")
RULE_START = re.compile(r"^\s+rules:[ \t]*$")


def _indent(line: str) -> int:
    return len(line) - len(line.lstrip())


def _parents(lines: list[str], index: int) -> list[str]:
    """List the keys that hold the line at `index`, nearest first."""
    parents: list[str] = []
    indent = _indent(lines[index])
    for line in reversed(lines[:index]):
        if (
            line.strip()
            and not line.lstrip().startswith("#")
            and _indent(line) < indent
        ):
            parents.append(line.strip())
            indent = _indent(line)
    return parents


def _block_end(lines: list[str], start: int) -> int:
    """Return the line after the block of the `rules:` key at `start`.

    YAML lets a list's dashes sit at the indent of their key, and a comment between
    two such rules belongs to the block when a dash follows it.
    """
    indent = _indent(lines[start])
    end = start + 1
    pending = end
    while end < len(lines):
        line = lines[end].lstrip()
        if _indent(lines[end]) <= indent:
            if line.startswith("- ") and _indent(lines[end]) == indent:
                pending = end + 1
            elif not (line.startswith("#") and _indent(lines[end]) == indent):
                break
        else:
            pending = end + 1
        end += 1
    return pending


def _exclusion_rules(
    lines: list[str],
) -> tuple[list[str], list[list[str]], list[str]] | None:
    """Split a golangci file into the lines before the rules, each rule, and the rest.

    A rule is its `- ` line, its lines below, and the comments right above it. Any
    line of the block before the first rule belongs to the lines before it.
    """
    # Only linters.exclusions.rules: other lists of rules turn linters on.
    start = next(
        (
            i
            for i, line in enumerate(lines)
            if RULE_START.match(line)
            and _parents(lines, i) == ["exclusions:", "linters:"]
        ),
        None,
    )
    if start is None:
        return None
    end = _block_end(lines, start)
    block = lines[start + 1 : end]
    items = [i for i, line in enumerate(block) if line.lstrip().startswith("- ")]
    if not items:
        return lines[: start + 1], [], lines[end:]
    indent = _indent(block[items[0]])
    items = [i for i in items if _indent(block[i]) == indent]
    starts = []
    for item in items:
        first = item
        while first > 0 and block[first - 1].lstrip().startswith("#"):
            first -= 1
        starts.append(first)
    head = lines[: start + 1] + block[: starts[0]]
    rules = [block[a:b] for a, b in zip(starts, [*starts[1:], len(block)], strict=True)]
    return head, rules, lines[end:]


def _shrinks(old: bytes, new: bytes) -> bool:
    """Say whether the new golangci text is the old one with whole rules deleted.

    Blank lines don't count, so the one after a deleted rule can go or stay.
    """
    old_lines, new_lines = (
        [line for line in text.decode().splitlines() if line.strip()]
        for text in (old, new)
    )
    split = _exclusion_rules(old_lines)
    if split is None:
        return False
    head, rules, tail = split
    if new_lines[: len(head)] != head:
        return False
    rest = new_lines[len(head) :]
    if len(rest) < len(tail) or rest[len(rest) - len(tail) :] != tail:
        return False
    middle = rest[: len(rest) - len(tail)]
    pos = 0
    for rule in rules:
        if middle[pos : pos + len(rule)] == rule:
            pos += len(rule)
    return pos == len(middle)


# The value of `Packages` in a Vale config: its line and each line that continues it.
PACKAGES = re.compile(r"^Packages[ \t]*=(?:.*\\\n)*.*", re.MULTILINE)
# The version in the download address of a release on GitHub, after what stays.
VERSION = re.compile(
    r"(https://github\.com/[^/\s,]+/[^/\s,]+/releases/download/)v\d+(?:\.\d+)*(?=/)"
)


def _bumps(old: bytes, new: bytes) -> bool:
    """Say whether the new Vale config is the old one with other package versions."""
    before, after = (
        PACKAGES.sub(lambda value: VERSION.sub(r"\1", value[0]), text.decode())
        for text in (old, new)
    )
    return before == after


# Tables of `[tool]` that no linter reads. Every other table may switch a rule off.
FREE_TOOLS = frozenset(
    {"uv", "pytest", "mutmut", "coverage", "hatch", "setuptools", "pdm", "poetry"}
)
TIGHT_KEY = re.compile(r"ignore|exclude")  # a list under it only switches rules off


def _table_loosens(
    old: object, table: dict[str, object], *, tight: bool, fresh: bool
) -> bool:
    before = cast("dict[str, object]", old) if isinstance(old, dict) else {}
    if not (tight or fresh) and any(name not in table for name in before):
        return True
    return any(
        _loosens(before.get(name), value, name, tight=tight, fresh=fresh)
        for name, value in table.items()
    )


def _list_loosens(
    old: object, items: list[object], key: str, *, tight: bool, fresh: bool
) -> bool:
    before = cast("list[object]", old) if isinstance(old, list) else []
    if tight and not any(type(item) in {dict, list} for item in items):
        kept = {json.dumps(item, sort_keys=True) for item in before}
        return any(json.dumps(item, sort_keys=True) not in kept for item in items)
    # A list that was absent has the linter's defaults, so even an empty one counts.
    if not (tight or fresh) and (old is None or len(items) != len(before)):
        return True
    padded = [*before, *[None] * len(items)]
    return any(
        _loosens(was, item, key, tight=tight, fresh=fresh)
        for was, item in zip(padded, items, strict=False)
    )


def _loosens(old: object, new: object, key: str, *, tight: bool, fresh: bool) -> bool:
    """Say whether `new` switches off more than `old` under one key.

    A value under a key about ignores or excludes may lose entries and gain none,
    at any depth. Anything else must stay as it was, so a changed limit, a lost
    rule or a lost contract counts, and lists compare by position. In a new file
    (`fresh`) only the ignores count.
    """
    tight = tight or bool(TIGHT_KEY.search(key))
    if isinstance(new, dict):
        table = cast("dict[str, object]", new)
        return _table_loosens(old, table, tight=tight, fresh=fresh)
    if isinstance(new, list):
        items = cast("list[object]", new)
        return _list_loosens(old, items, key, tight=tight, fresh=fresh)
    return not fresh and old != new


def _grew(old: bytes | None, new: bytes) -> bool:
    """Say whether a pyproject.toml switches off more than the old one did."""
    before = tomllib.loads(old.decode()).get("tool", {}) if old else {}
    after = tomllib.loads(new.decode()).get("tool", {})
    if any(name not in after and name not in FREE_TOOLS for name in before):
        return True
    return any(
        _loosens(before.get(name), table, name, tight=False, fresh=old is None)
        for name, table in after.items()
        if name not in FREE_TOOLS
    )


def check_settings(root: Path, base: str, head: str) -> list[str]:
    """Refuse a change of linter settings that comes with any other file."""
    diff = git_output(root, "diff", "--name-only", "--no-renames", "-z", base, head)
    paths = [os.fsdecode(raw) for raw in diff.split(b"\0") if raw]
    settings = [
        path
        for path in paths
        if CHECK_FILES.search(path)
        or ACTIVE_COPIES.search(path)
        or (SETTINGS.search(path) and not _fixture(path))
    ]
    # A list of exceptions may get shorter beside code, but not longer.
    pyprojects = [p for p in paths if p.endswith("pyproject.toml") and not _fixture(p)]
    before, after = (
        _batch_read(root, base, pyprojects),
        _batch_read(root, head, pyprojects),
    )
    settings.extend(
        path
        for path in pyprojects
        if path in after and _grew(before.get(path), after[path])
    )
    if not settings or len(settings) == len(paths):
        return []
    # What each of these files may still change beside other files.
    allowed = {".vale.ini": _bumps} | {
        p: _shrinks for p in settings if GOLANGCI.search(p) and not _fixture(p)
    }
    before, after = (
        _batch_read(root, base, list(allowed)),
        _batch_read(root, head, list(allowed)),
    )
    settings = [
        p
        for p in settings
        if not (p in before and p in after and allowed[p](before[p], after[p]))
    ]
    if not settings:
        return []
    return [
        f"settings go alone: {', '.join(settings)}",
        "put them in a pull request of their own. To move code that a setting names,",
        "first add the new path to the setting there, then move the code.",
    ]


def check(root: Path, base: str, head: str) -> list[str]:
    base = git_output(root, "merge-base", "--", base, head).decode().strip()
    return (
        added_draft(root, base, head)
        + check_instruction_budgets(root, base, head)
        + check_go_lengths(root, base, head)
        + check_suppressions(root, base, head)
        + check_settings(root, base, head)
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
