# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Reject growing lint allowances, and loosened settings that don't go alone."""

import argparse
import json
import os
import re
import sys
import tokenize
from collections import Counter, defaultdict
from io import BytesIO
from pathlib import Path
from typing import NamedTuple, cast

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
    for comment in _extract_comments(path, content):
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
                    )
                )
            continue
        lines = comment.body.split("\n")
        for offset, body in enumerate(lines):
            number = comment.line + offset
            found = _parse_line(path, number, body, reasons.get(number - 1, ""))
            items.extend(found)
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


SETTINGS = re.compile(
    r"(?:^|/)(?:\.golangci[\w.-]*\.ya?ml|\.go-arch-lint\.yml|nogo_config\.json|\.vale\.ini"
    r"|\.?ruff\.toml|\.?rumdl\.toml|\.ryl\.toml|tombi\.toml|pyproject\.toml|\.cspell\.jsonc"
    r"|\.gitleaks\.toml|\.editorconfig-checker\.json|zizmor\.yml|actionlint\.yaml"
    r"|agent-instruction-budgets\.toml)$|(?:^|/)\.vale/|^rules/lint/"
)
# New words and a check's own tests neither count as settings nor as other changes.
NEUTRAL = re.compile(
    r"(?:^|/)(?:\.cspell-words|accept)\.txt$|^rules/lint/(?:tests|vocabulary)/|^\.vale/.+/tests/"
)
CONFIG_EXT = (".yml", ".yaml", ".toml", ".json", ".jsonc", ".ini", ".txt")
KEY = re.compile(r"""(?:- )?["']?([\w.-]+)["']?\s*[:=]""")
SWITCH_OFF_KEY = re.compile(
    r"exclu|ignore(?!case)|disable|allow-?list|skip|^common[CV]", re.IGNORECASE
)
SWITCH_ON_KEY = re.compile(
    r"^(?:enable|deny|forbid|select|extend-select|only_files|BasedOnStyles)$|banned-api"
)
QUOTED_OR_COMMENT = re.compile(r""""[^"]*"|'[^']*'|\s+#.*""")
ANY_DEPENDENCY = re.compile(r"\b(?:any\w*Deps|depOnAny\w+)\s*:\s*(true|false)")


def _entries(path: str, content: bytes) -> list[tuple[tuple[str, ...], str]]:
    """Return each line of a settings file with its section and parent keys."""
    section = ""
    parents: list[tuple[int, str]] = []
    found: list[tuple[tuple[str, ...], str]] = []
    for line in content.decode("utf-8", errors="replace").splitlines():
        body = line.strip()
        if not body or body.startswith(("#", ";", "//")):
            continue
        if line.startswith("["):
            section = body.strip("[]")
            parents.clear()
            continue
        indent = len(line) - len(line.lstrip()) + body.startswith("-")
        while parents and parents[-1][0] >= indent:
            parents.pop()
        key = KEY.match(body)
        parents.append((indent, key[1] if key else ""))
        found.append(((section, *(name for _, name in parents)), body))
    # Only a pyproject.toml's tool tables are settings, and uv's aren't.
    if path.endswith("pyproject.toml"):
        return [e for e in found if re.match(r"tool\.(?!uv\b)", e[0][0])]
    return found


def _switches(path: str, entries: list[tuple[tuple[str, ...], str]]) -> list[int]:
    """Count what a settings file switches off and on."""
    off = on = 0
    for keys, body in entries:
        code = QUOTED_OR_COMMENT.sub(lambda m: "" if "#" in m[0][:2] else "_", body)
        value = re.sub(r"^[^=:\[{]*[=:]", "", code)
        items = sum(1 for item in value.split(",") if item.strip(" []{}"))
        if path.endswith("/alerts.txt"):
            off += int(body.split()[0])
        elif switch := ANY_DEPENDENCY.search(body):
            off += switch[1] == "true"
        elif re.search(r"""[=:]\s*"error\"""", body):
            on += items
        elif any(map(SWITCH_OFF_KEY.search, keys)) or re.search(
            r"""[=:]\s*(?:NO\b|false\b|"ignore")""", body
        ):
            off += items
        elif any(map(SWITCH_ON_KEY.search, keys)) or path.endswith("/reject.txt"):
            on += items
    return [off, on]


def _widened(
    base: list[tuple[tuple[str, ...], str]], head: list[tuple[tuple[str, ...], str]]
) -> list[str]:
    """Name the old architecture components that may now depend on more."""
    old, new = defaultdict[str, set[str]](set), defaultdict[str, set[str]](set)
    for deps, entries in ((old, base), (new, head)):
        for keys, body in entries:
            if keys[1:2] in {("deps",), ("components",)} and keys[2:]:
                words = re.findall(r"[\w-]+", body.split("#")[0])
                deps[keys[2]].update(words if keys[1] == "deps" else ())
    # Depending on a component that the change adds comes with a new package.
    ignored = (new.keys() - old.keys()) | {"mayDependOn", "canUse"}
    return sorted(c for c in old.keys() & new.keys() if new[c] - old[c] - ignored)


def _judge(path: str, before: bytes | None, after: bytes) -> tuple[bool, str]:
    """Say whether a settings file got looser, and what a reviewer has to check."""
    old, new = _entries(path, before or b""), _entries(path, after)
    if Counter(old) == Counter(new):
        return False, ""
    (off, on), (now_off, now_on) = _switches(path, old), _switches(path, new)
    # A new rule with its exceptions can't be told apart this way.
    looser = now_on < on or (now_off > off and now_on <= on)
    if before is not None and looser and path.endswith(CONFIG_EXT):
        return True, ""
    if before is not None and path.endswith(".go-arch-lint.yml"):
        wider = ", ".join(_widened(old, new))
        return False, f"{path}: wider dependencies of {wider}" if wider else ""
    return False, path


def check_settings(root: Path, base: str, head: str) -> list[str]:
    """Refuse a loosened setting beside other changes, and list what's unclear."""
    diff = git_output(root, "diff", "--name-only", "--no-renames", "-z", base, head)
    paths = [os.fsdecode(raw) for raw in diff.split(b"\0") if raw]
    paths = [path for path in paths if not NEUTRAL.search(path)]
    settings = [
        path
        for path in paths
        if SETTINGS.search(path)
        and not (is_excluded(path) or re.search(r"(?:^|/)(?:tests|e2e)/", path))
    ]
    before, after = _batch_read(root, base, settings), _batch_read(root, head, settings)
    # A pyproject.toml whose tool tables stay the same is an ordinary change.
    settings = [
        path
        for path in settings
        if not path.endswith("pyproject.toml")
        or _entries(path, before.get(path, b"")) != _entries(path, after.get(path, b""))
    ]
    if len(settings) == len(paths):
        return []
    judged = {p: _judge(p, before.get(p), after.get(p, b"")) for p in settings}
    if unclear := "".join(f"- {note}\n" for _, note in judged.values() if note):
        text = f"Settings changed beside other files. Is a rule looser?\n{unclear}"
        with Path(os.environ.get("GITHUB_STEP_SUMMARY", os.devnull)).open("a") as out:
            out.write(text)
        sys.stdout.write(text)
    if not (loosened := [path for path, (looser, _) in judged.items() if looser]):
        return []
    return [
        f"a looser setting goes alone: {', '.join(loosened)}",
        "move it into its own pull request, and merge that one first",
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
