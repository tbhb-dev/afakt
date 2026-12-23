# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Fail when a crypto building block exception in .golangci.yml is stale."""

import re
from pathlib import Path

import yaml

RULE_NAME = "crypto building blocks"
REQUIRED_DESC = (
    "use a maintained library, or add this package to the list with a reason"
)
PATH_RE = re.compile(r"^\(\^\|/\)(.+)/\[\^/\]\+\\\.go\$$")
TEXT_RE = re.compile(
    rf"^\^import '\(([^)]+)\)' is not allowed from list '{re.escape(RULE_NAME)}'$"
)
COMMENT_OR_STR = re.compile(r'/\*.*?\*/|//[^\n]*|"(?:\\.|[^"\\])*"|`[^`]*`', re.DOTALL)
DECL_START = re.compile(r"(?m)^(?:const|type|var|func)\b")
IMPORT_STMT = re.compile(r"\bimport\s*(?:\(([^)]*)\)|([^\n;]+))")
IMPORT_SPEC = re.compile(r'(?:[A-Za-z_.]+\s+)?(["`])([^"`]+)\1')
REASON_LINE = re.compile(r"^\s*# Reason: \S")


def _strip_comments(source: str) -> str:
    def _replace(match: re.Match[str]) -> str:
        token = match.group(0)
        if token.startswith("/*"):
            newlines = token.count("\n")
            return "\n" * newlines if newlines else " "
        if token.startswith("//"):
            return ""
        return token

    return COMMENT_OR_STR.sub(_replace, source)


def _imports(source: str) -> set[str]:
    clean = _strip_comments(source)
    header = DECL_START.split(clean, maxsplit=1)[0]
    found: set[str] = set()
    for match in IMPORT_STMT.finditer(header):
        body = match.group(1) or match.group(2)
        for spec in IMPORT_SPEC.finditer(body):
            found.add(spec.group(2))
    return found


def _parse_exceptions(config_text: str) -> list[tuple[str, list[str]]]:
    data = yaml.safe_load(config_text)
    lines = config_text.splitlines()
    entries: list[tuple[str, list[str]]] = []
    for rule in data["linters"]["exclusions"]["rules"]:
        if rule.get("linters") != ["depguard"]:
            continue
        path_match = PATH_RE.fullmatch(rule["path"])
        text_match = TEXT_RE.fullmatch(rule["text"])
        assert path_match is not None, f"unexpected exclusion path: {rule['path']}"
        assert text_match is not None, f"unexpected exclusion text: {rule['text']}"
        idx = next(i for i, line in enumerate(lines) if rule["path"] in line)
        assert idx > 0, f"missing '# Reason: ...' line above {path_match.group(1)}"
        assert REASON_LINE.match(lines[idx - 1]), (
            f"missing '# Reason: ...' line above {path_match.group(1)}"
        )
        pkgs = [item.replace(r"\.", ".") for item in text_match.group(1).split("|")]
        entries.append((path_match.group(1), pkgs))
    return entries


def test_banned_list_has_required_message() -> None:
    """Every denied import carries the required message."""
    data = yaml.safe_load(Path(".golangci.yml").read_text())
    deny = data["linters"]["settings"]["depguard"]["rules"][RULE_NAME]["deny"]
    for item in deny:
        assert item["desc"] == REQUIRED_DESC


def test_crypto_exceptions_are_still_used() -> None:
    """Every excepted package still imports every listed dependency outside tests."""
    entries = _parse_exceptions(Path(".golangci.yml").read_text())
    seen: set[str] = set()
    assert entries
    for pkg_dir, allowed in entries:
        assert pkg_dir not in seen, f"duplicate exception for {pkg_dir}"
        seen.add(pkg_dir)
        used: set[str] = set()
        for go_file in Path(pkg_dir).glob("*.go"):
            if go_file.name.endswith("_test.go"):
                continue
            used.update(_imports(go_file.read_text()))
        unused = [pkg for pkg in allowed if pkg not in used]
        assert not unused, f"{pkg_dir} no longer imports {unused}"


def test_import_parser_ignores_comments_and_bodies() -> None:
    """Comments and function bodies do not count as imports."""
    sample = (
        "package p\n"
        '/*\nimport "crypto/aes"\n*/\n'
        '// import "crypto/des"\n'
        'import /* inline */ "C"\n'
        "import (\n"
        '    "crypto/hmac"\n'
        '    "unsafe"\n'
        ")\n"
        'func f() string { return `import "crypto/rsa"` }\n'
    )
    assert _imports(sample) == {"C", "crypto/hmac", "unsafe"}
