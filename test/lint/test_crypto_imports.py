# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Enforce the crypto building block ban and keep its exceptions current."""

import re
from pathlib import Path

import yaml

RULE_NAME = "crypto building blocks"
REQUIRED_DESC = (
    "use a maintained library, or add this package to the list with a reason"
)
PATH_RE = re.compile(r"^\(\^\|/\)(.+)/\[\^/\]\+\\\.go\$$")
TEXT_RE = re.compile(
    rf"^\^import '\(([^)]+)\)' is not allowed from list '{re.escape(RULE_NAME)}'$",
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


def _parse_deny_rules(config_text: str) -> list[tuple[str, str]]:
    data = yaml.safe_load(config_text)
    deny = data["linters"]["settings"]["depguard"]["rules"][RULE_NAME]["deny"]
    return [(item["pkg"], item["desc"]) for item in deny]


def _matches_deny(pkg: str, pattern: str) -> bool:
    if pattern.endswith("$"):
        return pkg == pattern[:-1]
    return pkg.startswith(pattern)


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


def _skipped(rel: Path) -> bool:
    if (
        "vendor" in rel.parts
        or "testdata" in rel.parts
        or rel.name.endswith("_test.go")
    ):
        return True
    # Under rules/, only the Go module's own code counts, without its fixtures.
    return rel.parts[0] == "rules" and (
        rel.parts[1] != "go" or rel.parts[2] in {"tests", "e2e"}
    )


def _find_violations(root: Path, config_text: str) -> list[str]:
    deny = _parse_deny_rules(config_text)
    exceptions = {
        pkg_dir: set(allowed) for pkg_dir, allowed in _parse_exceptions(config_text)
    }
    violations: list[str] = []
    for go_file in sorted(root.rglob("*.go")):
        rel = go_file.relative_to(root)
        if _skipped(rel):
            continue
        allowed = exceptions.get(rel.parent.as_posix(), set())
        for imp in sorted(_imports(go_file.read_text())):
            if imp in allowed:
                continue
            for pattern, desc in deny:
                if _matches_deny(imp, pattern):
                    violations.append(f"{rel.as_posix()}: {imp}: {desc}")
                    break
    return violations


def test_banned_list_has_required_message() -> None:
    """Every denied import carries the required message."""
    for _, desc in _parse_deny_rules(Path(".golangci.yml").read_text()):
        assert desc == REQUIRED_DESC


def _unused(root: Path, config_text: str) -> list[str]:
    """List what an exception allows and its package doesn't import outside tests.

    An exception can come before its package, because a change of the settings goes
    into a pull request of its own.
    """
    errors: list[str] = []
    for pkg_dir, allowed in _parse_exceptions(config_text):
        go_files = sorted((root / pkg_dir).glob("*.go"))
        if not go_files:
            continue
        used: set[str] = set()
        for go_file in go_files:
            if not go_file.name.endswith("_test.go"):
                used.update(_imports(go_file.read_text()))
        unused = [pkg for pkg in allowed if pkg not in used]
        if unused:
            errors.append(f"{pkg_dir} no longer imports {unused}")
    return errors


def test_crypto_exceptions_are_still_used() -> None:
    """Every excepted package still imports every listed dependency outside tests."""
    config = Path(".golangci.yml").read_text()
    folders = [pkg_dir for pkg_dir, _ in _parse_exceptions(config)]
    assert folders
    assert len(folders) == len(set(folders)), "a package has two exceptions"
    assert not _unused(Path(), config)


def test_an_exception_can_come_before_its_package(tmp_path: Path) -> None:
    """An exception passes until its package is there and lacks an import."""
    config = (
        "linters:\n"
        "  exclusions:\n"
        "    rules:\n"
        "      # Reason: allowed for test\n"
        "      - path: '(^|/)internal/seal/[^/]+\\.go$'\n"
        "        linters: [depguard]\n"
        "        text: \"^import '(crypto/aes|crypto/cipher)' is not allowed from list "
        f"'{RULE_NAME}'\"\n"
    )
    assert not _unused(tmp_path, config)

    folder = tmp_path / "internal/seal"
    folder.mkdir(parents=True)
    (folder / "seal.go").write_text('package seal\nimport "crypto/aes"\n')
    (folder / "seal_test.go").write_text('package seal\nimport "crypto/cipher"\n')
    assert _unused(tmp_path, config) == [
        "internal/seal no longer imports ['crypto/cipher']"
    ]


def test_no_unexcepted_crypto_imports() -> None:
    """No non-test Go file imports a banned package without an exception."""
    violations = _find_violations(Path(), Path(".golangci.yml").read_text())
    assert not violations, "\n".join(violations)


def test_find_violations_checks_all_platforms_cgo_and_nolint(tmp_path: Path) -> None:
    """Banned imports fail on macOS, Windows, cgo, and nolint files."""
    config = (
        "linters:\n"
        "  settings:\n"
        "    depguard:\n"
        "      rules:\n"
        f'        "{RULE_NAME}":\n'
        "          deny:\n"
        "            - pkg: crypto/aes$\n"
        f'              desc: "{REQUIRED_DESC}"\n'
        "            - pkg: golang.org/x/crypto\n"
        f'              desc: "{REQUIRED_DESC}"\n'
        "            - pkg: C$\n"
        f'              desc: "{REQUIRED_DESC}"\n'
        "            - pkg: unsafe$\n"
        f'              desc: "{REQUIRED_DESC}"\n'
        "  exclusions:\n"
        "    rules:\n"
        "      # Reason: allowed for test\n"
        "      - path: '(^|/)internal/ok/[^/]+\\.go$'\n"
        "        linters: [depguard]\n"
        f"        text: \"^import '(unsafe)' is not allowed from list '{RULE_NAME}'\"\n"
    )
    files = {
        "images/mac_darwin.go": '//go:build darwin\npackage p\nimport "crypto/aes"\n',
        "cmd/win_windows.go": '//go:build windows\npackage p\nimport "unsafe"\n',
        "deploy/cgo.go": 'package p\n/*\n#include <stdlib.h>\n*/\nimport "C"\n',
        "internal/suppressed/a.go": (
            'package p\nimport "golang.org/x/crypto/ssh" // nolint:depguard // bypass\n'
        ),
        "rules/go/private/p/a.go": (
            'package p\nimport "crypto/aes" // nolint:depguard // bypass\n'
        ),
        "rules/go/tests/p/a.go": 'package p\nimport "crypto/aes"\n',
        "rules/go/e2e/p/a.go": 'package p\nimport "crypto/aes"\n',
        "rules/lint/p/a.go": 'package p\nimport "crypto/aes"\n',
        "internal/ok/allowed.go": 'package p\nimport "unsafe"\n',
        "internal/ok/not_exact.go": 'package p\nimport "crypto/aes/sub"\n',
        "internal/ok/clean.go": 'package p\nimport "fmt"\n',
        "vendor/v/v.go": 'package p\nimport "crypto/aes"\n',
        "internal/testdata/t.go": 'package p\nimport "crypto/aes"\n',
        "internal/ok/a_test.go": 'package p\nimport "crypto/aes"\n',
    }
    for rel, content in files.items():
        target = tmp_path / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(content)

    assert _find_violations(tmp_path, config) == [
        f"cmd/win_windows.go: unsafe: {REQUIRED_DESC}",
        f"deploy/cgo.go: C: {REQUIRED_DESC}",
        f"images/mac_darwin.go: crypto/aes: {REQUIRED_DESC}",
        f"internal/suppressed/a.go: golang.org/x/crypto/ssh: {REQUIRED_DESC}",
        f"rules/go/private/p/a.go: crypto/aes: {REQUIRED_DESC}",
    ]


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
