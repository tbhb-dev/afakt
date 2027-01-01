# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

import re
import sys
lazy from collections.abc import Mapping
lazy from pathlib import Path

import pytest
lazy from pytest_mock import MockerFixture

from lint import check_lint_baselines as checker
from lint.check_lint_baselines import (
    ACTIVE_COPIES,
    GREP_PATTERN,
    SETTING_NAMES,
    SETTING_PATHS,
    _scan_file,
    check,
    main,
    scan_suppressions,
)
from lint.private.git_read import GitError, git_output

MAX_LINES = 5
GOOD_REASON = "matches upstream protocol field name exactly"


@pytest.fixture
def repo(tmp_path: Path) -> Path:
    git_output(tmp_path, "init", "-q")
    git_output(tmp_path, "config", "user.name", "Test User")
    git_output(tmp_path, "config", "user.email", "test@example.com")
    git_output(tmp_path, "config", "commit.gpgsign", "false")
    return tmp_path


def write(repo: Path, name: str, content: str) -> None:
    path = repo / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def commit(repo: Path) -> str:
    git_output(repo, "add", ".")
    git_output(repo, "commit", "-qm", "fixture")
    return git_output(repo, "rev-parse", "HEAD").decode().strip()


def assert_helpful(errors: list[str]) -> None:
    assert 0 < len(errors) <= MAX_LINES
    joined = "\n".join(errors).lower()
    assert "new:" in joined
    assert "fix the code first" in joined
    assert "remove an old exception" in joined
    assert "its own pr" in joined


@pytest.mark.parametrize("pcre", [True, False])
def test_bounded_search_matches_original(
    repo: Path, mocker: MockerFixture, monkeypatch: pytest.MonkeyPatch, *, pcre: bool
) -> None:
    # Exercise Unicode even when the test runner starts in the C locale.
    if sys.platform == "linux":
        monkeypatch.setenv("LC_ALL", "C.UTF-8")
    write(repo, "a space.py", "# pyrefly:\u3000ignore[bad]\n")
    write(repo, "b.go", "//nol\u0131nt:mnd\n")
    write(repo, "c.py", "# pyrefly:\u00a0ignore[bad]\n")
    write(repo, "d.go", "//NOLINT:gosec\n//nolint:mnd\n")
    write(repo, "e.py", 'text = "noqa"\n')
    write(repo, "binary.go", "\0//nolint:mnd\n")
    write(repo, "vendor/v.go", "//nolint:mnd\n")
    write(repo, "third_party/t.go", "//nolint:mnd\n")
    head = commit(repo)
    original = git_output(
        repo,
        "grep",
        "-I",
        "-i",
        "-z",
        "-l",
        "-E",
        GREP_PATTERN,
        head,
        "--",
        ":!vendor",
        ":!third_party",
    )
    paths = [
        raw.decode().removeprefix(f"{head}:") for raw in original.split(b"\0") if raw
    ]
    if sys.platform == "linux":
        assert paths == ["a space.py", "b.go", "d.go", "e.py"]
    expected = [
        s for path in paths for s in _scan_file(path, (repo / path).read_bytes())
    ]
    searches: list[bytes] = []

    def run_git(root: Path, *args: str, input_bytes: bytes | None = None) -> bytes:
        if "grep" in args:
            assert args[:3] == ("-c", "grep.threads=2", "grep")
            if not pcre and "-P" in args:
                raise GitError(128, args, stderr=b"cannot use Perl-compatible regexes")
        out = git_output(root, *args, input_bytes=input_bytes)
        if "grep" in args:
            searches.append(out)
        return out

    mocker.patch.object(checker, "git_output", autospec=True, side_effect=run_git)
    assert scan_suppressions(repo, head) == expected
    assert searches == [original]


def test_no_matches_and_bad_revision(repo: Path) -> None:
    write(repo, "a.go", "package a\n")
    assert scan_suppressions(repo, commit(repo)) == []
    with pytest.raises(GitError) as error:
        scan_suppressions(repo, "missing-revision")
    assert error.value.returncode != 1


def test_one_new_suppression_among_many_changed_files(repo: Path) -> None:
    for i in range(200):
        write(repo, f"file{i}.go", "package a\n")
    base = commit(repo)
    for i in range(200):
        write(repo, f"file{i}.go", "package b\n")
    write(repo, "file99.go", "package b\n//nolint:mnd\n")
    errors = check(repo, base, commit(repo))
    assert errors[:2] == [
        "suppressions grew from 0 to 1 (one in, one out)",
        "new: file99.go:2 nolint (reason has 0 words, need 5-12)",
    ]


@pytest.mark.parametrize(
    ("path", "line", "expected_count", "expected_bare"),
    [
        ("a.go", f"//nolint:gosec,mnd // {GOOD_REASON}\n", 2, False),
        ("a.go", f"///nolint:gosec,mnd // {GOOD_REASON}\n", 2, False),
        ("a.go", f"//exhaustive:ignore // {GOOD_REASON}\n", 1, False),
        (
            "a.go",
            f"//revive:disable-line:unchecked-type-assertion // {GOOD_REASON}\n",
            1,
            False,
        ),
        ("a.go", f"//revive:disable:cyclomatic,defer // {GOOD_REASON}\n", 2, False),
        (
            "a.go",
            f"//revive:disable-next-line:function-result-limit // {GOOD_REASON}\n",
            1,
            False,
        ),
        ("a.go", f"//lint:ignore U1000 {GOOD_REASON}\n", 1, False),
        ("a.go", f"//coverage:ignore {GOOD_REASON}\n", 1, False),
        ("a.go", f"// ast-grep-ignore: r-1 -- {GOOD_REASON}\n", 1, False),
        ("a.go", f"// #nosec G204 G304 -- {GOOD_REASON}\n", 2, False),
        ("a.go", f"//gosec:disable G204 -- {GOOD_REASON}\n", 1, False),
        ("a.py", f"x = 1  # noqa: S603, S607  # {GOOD_REASON}\n", 2, False),
        ("a.py", f"x = 1  #nosec B603, B607  # {GOOD_REASON}\n", 2, False),
        ("a.py", f"x = 1  # nosec: assert_used  # {GOOD_REASON}\n", 1, False),
        ("a.py", f"x = 1  # type: ignore[arg-type]  # {GOOD_REASON}\n", 1, False),
        ("a.py", f"x = 1  # pyright: ignore[reportAny]  # {GOOD_REASON}\n", 1, False),
        ("a.py", "# pyrefly: ignore[bad-call, bad-return]\n", 2, False),
        ("a.py", "# pyrefly: ignore-errors[bad-return]\n", 1, False),
        ("a.py", "# pyre-ignore[bad-return]\n", 1, False),
        ("a.py", "# ruff: disable[S404, S603]\n", 2, False),
        ("a.py", "# ruff: file-ignore[S404]\n", 1, False),
        ("a.py", "# ruff: ignore[S404]\n", 1, False),
        ("a.py", "import a  # deptry: ignore[DEP001,DEP003]\n", 2, False),
        ("a.py", "# pylint: disable-next=no-member,unused-import\n", 2, False),
        ("a.py", "# pylint: skip-file\n", 1, True),
        ("a.py", "# complexipy: ignore\n", 1, False),
        ("a.py", "# fmt: off\n", 1, False),
        ("a.py", "# yapf: disable\n", 1, False),
        ("a.sh", f"# shellcheck disable=SC2016  # {GOOD_REASON}\n", 1, False),
        (
            "a.ts",
            f"// eslint-disable-next-line no-console -- {GOOD_REASON}\n",
            1,
            False,
        ),
        ("a.ts", f"// @ts-ignore {GOOD_REASON}\n", 1, False),
        ("a.ts", f"/// @ts-ignore {GOOD_REASON}\n", 1, False),
        ("a.ts", f"// @ts-expect-error {GOOD_REASON}\n", 1, False),
        ("a.ts", f"// @ts-nocheck {GOOD_REASON}\n", 1, False),
        ("a.ts", f"/** @alias {GOOD_REASON} */\n", 1, False),
        ("a.ts", f"// biome-ignore lint/style/useConst: {GOOD_REASON}\n", 1, False),
        (
            "a.ts",
            "// biome-ignore-all lint/style/useConst: owned elsewhere\n",
            1,
            False,
        ),
        (
            "a.ts",
            "// biome-ignore-start lint/style/useConst: owned elsewhere\n",
            1,
            False,
        ),
        ("a.ts", "// cSpell:disable-next-line\n", 1, False),
        ("a.md", "<!-- spell-checker:disable -->\n", 1, False),
        ("a.md", "<!-- cspell:ignore usefulword anotherword -->\n", 2, False),
        ("a.py", "# cspell:ignoreRegExp /prefix_.*/\n", 1, False),
        ("a.py", "# cspell:enableCompoundWords\n", 1, False),
        (
            "a.css",
            f"/* stylelint-disable-next-line color-hex -- {GOOD_REASON} */\n",
            1,
            False,
        ),
        ("a.md", f"<!-- vale off -- {GOOD_REASON} -->\n", 1, True),
        ("a.md", f"<!-- vale Google.Quotes = NO -- {GOOD_REASON} -->\n", 1, False),
        ("a.md", '<!-- vale Google.Quotes["test"] = NO -->\n', 1, False),
        ("a.md", "<!-- vale styles = Google -->\n", 1, True),
        ("a.css", f"/* token-check: allow {GOOD_REASON} */\n", 1, False),
        (
            "BUILD.bazel",
            f"# buildifier: disable=bzl-visibility  # {GOOD_REASON}\n",
            1,
            False,
        ),
        ("a.sh", f"# gitleaks:allow  # {GOOD_REASON}\n", 1, False),
        (
            "a.md",
            f"<!-- rumdl-disable-line MD013 MD033 -- {GOOD_REASON} -->\n",
            2,
            False,
        ),
        ("a.md", f"<!-- markdownlint-disable MD013 -- {GOOD_REASON} -->\n", 1, False),
        ("a.md", "<!-- prettier-ignore -->\n", 1, False),
        (
            "a.yml",
            f"# yamllint disable-line rule:line-length  # {GOOD_REASON}\n",
            1,
            False,
        ),
        ("a.yml", "# ryl disable-line rule:line-length\n", 1, False),
        ("a.yml", "# ryl format-ignore\n", 1, False),
        ("a.yml", "# ryl format-disable\n", 1, False),
        ("a.yml", "on: push  # zizmor: ignore[audit-one, audit-two]\n", 2, False),
        ("a.toml", f"#:tombi schema.strict = false  # {GOOD_REASON}\n", 1, False),
        (
            "a.toml",
            f"# tombi: lint.rules.key-empty.disabled = true  # {GOOD_REASON}\n",
            1,
            False,
        ),
        ("a.toml", f"# tombi: format.disabled = true  # {GOOD_REASON}\n", 1, False),
        ("a.toml", "#:tombi lint.disabled = true\n", 1, False),
        ("a.sh", f"# editorconfig-checker-disable-line  # {GOOD_REASON}\n", 1, False),
    ],
)
def test_every_directive_kind(
    repo: Path, path: str, line: str, expected_count: int, *, expected_bare: bool
) -> None:
    write(repo, "README.md", "base\n")
    base = commit(repo)
    write(repo, path, line)
    head = commit(repo)
    items = scan_suppressions(repo, head)
    assert sum(item.count for item in items) == expected_count
    assert items[0].bare is expected_bare
    assert_helpful(check(repo, base, head))


@pytest.mark.parametrize(
    ("path", "line"),
    [
        ("a.go", f"//nolint // {GOOD_REASON}\n"),
        ("a.go", f"///nolint // {GOOD_REASON}\n"),
        ("a.go", f"//revive:disable // {GOOD_REASON}\n"),
        ("a.go", f"//revive:disable-line // {GOOD_REASON}\n"),
        ("a.go", f"//revive:disable-next-line // {GOOD_REASON}\n"),
        ("a.go", f"//lint:ignore // {GOOD_REASON}\n"),
        ("a.go", f"// ast-grep-ignore -- {GOOD_REASON}\n"),
        ("a.py", f"x = 1  # ruff: noqa  # {GOOD_REASON}\n"),
        ("a.py", f"x = 1  # type: ignore  # {GOOD_REASON}\n"),
        ("a.py", f"x = 1  # pyright: ignore[]  # {GOOD_REASON}\n"),
        ("a.ts", f"// eslint-disable-next-line -- {GOOD_REASON}\n"),
        ("a.css", f"/* stylelint-disable -- {GOOD_REASON} */\n"),
        ("BUILD.bazel", f"# buildifier: disable  # {GOOD_REASON}\n"),
        ("a.md", f"<!-- rumdl-disable -- {GOOD_REASON} -->\n"),
        ("a.yml", f"# ryl disable-line  # {GOOD_REASON}\n"),
    ],
)
def test_bare_directive_fails_even_with_one_out(
    repo: Path, path: str, line: str
) -> None:
    write(repo, "old.go", "package p //nolint:errcheck // old\n")
    base = commit(repo)
    (repo / "old.go").unlink()
    write(repo, path, line)
    errors = check(repo, base, commit(repo))
    assert_helpful(errors)
    assert "missing linter name" in "\n".join(errors)


def test_all_directives_in_comments_count(repo: Path) -> None:
    write(repo, "a.py", "import a  # nosec B404  # noqa: S404\n")
    write(repo, "b.py", f"import b  # {GOOD_REASON}  # noqa: S404\n")
    write(repo, "a.ts", f"/*\n * eslint-disable no-console -- {GOOD_REASON}\n */\n")
    write(repo, "b.ts", "// biome-ignore-end lint/style/useConst: end of range\n")
    items = scan_suppressions(repo, commit(repo))
    assert [(s.path, s.line, s.kind, s.rules, s.reason) for s in items] == [
        ("a.py", 1, "nosec", ("b404",), ""),
        ("a.py", 1, "noqa", ("s404",), ""),
        ("a.ts", 2, "eslint-disable", ("no-console",), GOOD_REASON),
        ("b.py", 1, "noqa", ("s404",), ""),
    ]


def test_second_directive_grows_total(repo: Path) -> None:
    original = f"import a  # nosec B404 -- {GOOD_REASON}"
    write(repo, "a.py", f"{original}\n")
    base = commit(repo)
    write(
        repo, "a.py", f"{original} # noqa: S404 # fixed command takes no user input\n"
    )
    errors = check(repo, base, commit(repo))
    assert errors[:2] == [
        "suppressions grew from 1 to 2 (one in, one out)",
        "new: a.py:1 noqa",
    ]


def test_inline_rule_configuration(repo: Path) -> None:
    write(
        repo,
        "a.ts",
        f"// {GOOD_REASON}\n"
        '/* eslint no-console: "off",\n'
        "   eqeqeq: 0, max-lines: [2, {max: 200}] */\n",
    )
    write(
        repo,
        "a.md",
        "<!-- rumdl-configure-file\n"
        '{"MD007": false, "MD012": true, "MD013": {"code_blocks": false}}\n'
        "-->\n",
    )
    items = scan_suppressions(repo, commit(repo))
    assert [(s.path, s.line, s.rules, s.reason) for s in items] == [
        ("a.md", 1, ("md007",), ""),
        ("a.ts", 2, ("eqeqeq", "no-console"), GOOD_REASON),
    ]


@pytest.mark.parametrize(
    ("path", "reason_comment", "directive"),
    [
        ("a.md", "<!-- {} -->", "<!-- vale Google.Quotes = NO -->"),
        ("a.mdx", "{{/* {} */}}", "{/* vale Google.Quotes = NO */}"),
        ("a.yml", "# {}", "key: value  # yamllint disable-line rule:line-length"),
        ("a.yaml", "# {}", "# ryl disable-line rule:line-length"),
        ("a.yaml", "# {}", "# ryl format-ignore"),
        ("a.toml", "# {}", "#:tombi format.disabled = true"),
        ("a.sh", "# {}", "# cspell:ignore validword"),
    ],
)
def test_reason_on_previous_line(
    repo: Path, path: str, reason_comment: str, directive: str
) -> None:
    write(repo, "old.go", "package p //nolint:errcheck // old\n")
    base = commit(repo)
    (repo / "old.go").unlink()
    reason = reason_comment.format(GOOD_REASON)
    for prefix in ("", f"{reason}\n\n", f"key: value  {reason}\n"):
        write(repo, path, f"{prefix}{directive}\n")
        assert "reason has 0 words" in "\n".join(check(repo, base, commit(repo)))
    write(repo, path, f"{reason}\n{directive}\n")
    assert check(repo, base, commit(repo)) == []


def test_move_and_one_in_one_out_pass_without_factory(repo: Path) -> None:
    assert not (repo / "factory").exists()
    write(repo, "a.go", "package p //nolint:gosec // old\n")
    base = commit(repo)
    git_output(repo, "mv", "a.go", "b.go")
    assert check(repo, base, commit(repo)) == []
    (repo / "b.go").unlink()
    write(repo, "c.py", "x = 1  # noqa: S603  # fixed command takes no user input\n")
    assert check(repo, base, commit(repo)) == []


@pytest.mark.parametrize(
    ("reason", "expected"),
    [
        ("too short", "2 words"),
        (
            "one two three four five six seven eight nine ten eleven twelve thirteen",
            "13 words",
        ),
        ("as above for the same path", "points elsewhere"),
        ("see below for full explanation", "points elsewhere"),
        ("same as the earlier check here", "points elsewhere"),
        ("existing old reason stays unique here", "duplicate reason"),
    ],
)
def test_bad_reason_fails(repo: Path, reason: str, expected: str) -> None:
    keep = "//nolint:gosec // existing old reason stays unique here\n"
    write(repo, "old.go", f"package p\n{keep}//nolint:mnd // spare\n")
    base = commit(repo)
    write(repo, "old.go", f"package p\n{keep}//nolint:errcheck // {reason}\n")
    errors = check(repo, base, commit(repo))
    assert_helpful(errors)
    assert expected in "\n".join(errors)


def test_exclusions_and_prose_do_not_count(repo: Path) -> None:
    write(repo, "a.md", "base\n")
    base = commit(repo)
    write(repo, "vendor/v.go", "package v //nolint:gosec\n")
    write(repo, "third_party/t.py", "x = 1  # noqa: S603\n")
    write(repo, "pkg/testdata/d.go", "package d //nolint:mnd\n")
    write(
        repo,
        "gen.go",
        "// Code generated by tool. DO NOT EDIT.\npackage g //nolint:gosec\n",
    )
    write(
        repo,
        "doc.md",
        "Talks about `//nolint:gosec` and\n```\n<!-- vale off -->\n```\n",
    )
    write(repo, "note.py", 'TEXT = "# noqa: S603"\n')
    write(repo, "rule.yaml", 'msg: "use ast-grep-ignore: r-1 -- reason"\n')
    assert check(repo, base, commit(repo)) == []


def test_go_length_limits(repo: Path) -> None:
    over = "package p\n" + "var _ = 0\n" * 400
    write(repo, "old.go", over)
    base = commit(repo)
    write(repo, "old.go", over + "// comment\n")
    assert check(repo, base, commit(repo)) == []
    write(repo, "old.go", over + "var _ = 1\n")
    write(repo, "new_test.go", "package p\n" + "var _ = 0\n" * 800)
    assert check(repo, base, commit(repo)) == [
        "new_test.go: 801 code lines (ceiling 800)",
        "old.go: 402 code lines (ceiling 401)",
    ]


def test_draft_and_instruction_budget_kept(
    repo: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    draft = ".github/PULL_REQUEST_DRAFT.md"
    write(repo, ".gitignore", f"{draft}\n")
    write(
        repo,
        ".github/agent-instruction-budgets.toml",
        'default_bytes = 20\n\n[files]\n"AGENTS.md" = 10\n',
    )
    write(repo, "AGENTS.md", "a" * 15)
    base = commit(repo)
    write(repo, draft, "draft\n")
    git_output(repo, "add", "-f", draft)
    write(repo, "AGENTS.md", "a" * 16)
    head = commit(repo)
    assert check(repo, base, head) == [
        f"{draft}: ignored draft file added",
        "AGENTS.md: 16 bytes (budget 10 bytes)",
    ]
    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(repo))
    monkeypatch.setattr(sys, "argv", ["lint_baselines", base, head])
    assert main() == 1


# One path for each pattern, so that a pattern with no case here fails the test below.
SETTING_SAMPLES = {
    r"\.golangci[\w.-]*\.ya?ml": "rules/go/.golangci.yml",
    r"nogo_config\.json": "nogo_config.json",
    r"[._]?vale\.ini": "rules/repo/baseline/kinds/go/vale.ini",
    r"\.editorconfig": ".editorconfig",
    r"\.?ruff\.toml": "rules/python/ruff.toml",
    r"\.?rumdl\.toml": ".rumdl.toml",
    r"\.ryl\.toml": ".ryl.toml",
    r"\.?tombi\.toml": "tombi.toml",
    r"\.cspell\.jsonc": ".cspell.jsonc",
    r"cspell\.config\.[cm]?js": "rules/lint/vocabulary/cspell.config.cjs",
    r"\.gitleaks\.toml": ".gitleaks.toml",
    r"\.editorconfig-checker\.json": ".editorconfig-checker.json",
    r"zizmor\.yml": ".github/zizmor.yml",
    r"actionlint\.yaml": ".github/actionlint.yaml",
    r"\.?biome\.jsonc?": "design/biome.json",
    r"tsconfig[\w.-]*\.json": "design/tsconfig.json",
    r"sgconfig\.ya?ml": "rules/lint/ast_grep/rules/efficiency/sgconfig.yml",
    r"\.dependency-cruiser\.[cm]?js": "design/.dependency-cruiser.cjs",
    r"REUSE\.toml": "REUSE.toml",
    r"\.?pre-commit-config\.yaml": ".pre-commit-config.yaml",
    r"\.markdown-links\.toml": "rules/.markdown-links.toml",
    r"agent-instruction-budgets\.toml": "agent-instruction-budgets.toml",
    r"(?:^|/)\.vale/.+\.ya?ml$": ".vale/afakt/Acronyms.yml",
    r"^rules/lint/gitleaks/[^/]+\.toml$": "rules/lint/gitleaks/base.toml",
    r"^rules/lint/ast_grep/rules/[^/]+/rules/[^/]+\.ya?ml$": (
        "rules/lint/ast_grep/rules/efficiency/rules/efficiency-001-go.yml"
    ),
    r"^rules/typescript/tsconfig/[^/]+\.json$": "rules/typescript/tsconfig/base.json",
    r"^api/lint\.json$": "api/lint.json",
}
# Settings that Bazel stages from a folder of test data into the checks that run.
ACTIVE_SAMPLES = [
    "rules/testdata/.cspell.jsonc",
    "rules/testdata/.vale.ini",
    "rules/testdata/.vale/project/Adverbs.yml",
]
CHECK_SAMPLES = [
    "rules/check_lint_baselines.py",
    "rules/lint/check_lint_baselines.py",
    "rules/lint/private/git_read.py",
    "rules/lint/private/instruction_budgets.py",
    "rules/lint/tests/test_check_lint_baselines.py",
    "ci/run/lint_baselines.sh",
]
# These change beside code for good reasons, so the rule leaves them out.
FREE_FILES = [
    "pyproject.toml",
    "rules/go/.go-arch-lint.yml",
    ".go-arch-lint.yml",
    ".rylignore",
    ".bazelignore",
    "test/layers/exceptions.yaml",
    "test/systems/exceptions.yaml",
    "test/lint/unused.txt",
    "ci/workflows/outside-bazel.yml",
    ".vale/alerts.txt",
    # Word lists change along with the text that uses a new word.
    ".cspell-words.txt",
    ".vale/config/vocabularies/project/accept.txt",
    ".vale/config/vocabularies/project/reject.txt",
    "rules/testdata/.vale/config/vocabularies/project/accept.txt",
]


def test_every_active_copy_sample_matches() -> None:
    assert all(ACTIVE_COPIES.search(path) for path in ACTIVE_SAMPLES)


def test_every_pattern_has_a_sample() -> None:
    assert set(SETTING_SAMPLES) == set(SETTING_NAMES) | set(SETTING_PATHS)
    for pattern, path in SETTING_SAMPLES.items():
        own = pattern if pattern in SETTING_PATHS else f"(?:^|/)(?:{pattern})$"
        assert re.search(own, path), (pattern, path)


@pytest.mark.parametrize(
    "setting", [*SETTING_SAMPLES.values(), *CHECK_SAMPLES, *ACTIVE_SAMPLES]
)
def test_settings_go_alone(repo: Path, setting: str) -> None:
    """A change of a setting refuses code beside it."""
    write(repo, setting, "x = 1\n")
    write(repo, "main.go", "package main\n")
    base = commit(repo)
    write(repo, setting, "x = 2\n")
    write(repo, "main.go", "package main\n\nfunc a() {}\n")
    errors = check(repo, base, commit(repo))
    assert errors[0] == f"settings go alone: {setting}"
    assert len(errors) <= MAX_LINES


@pytest.mark.parametrize("path", FREE_FILES)
def test_files_that_change_with_code_pass(repo: Path, path: str) -> None:
    write(repo, path, "x = 1\n")
    write(repo, "main.go", "package main\n")
    base = commit(repo)
    write(repo, path, "x = 2\ny = 3\n")
    write(repo, "main.go", "package main\n\nfunc a() {}\n")
    assert check(repo, base, commit(repo)) == []


def test_settings_in_a_fixture_folder_pass_beside_code(repo: Path) -> None:
    path = "rules/go/e2e/fixture/.golangci.yml"
    write(repo, path, "x = 1\n")
    base = commit(repo)
    write(repo, path, "x = 2\n")
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo)) == []


def test_settings_alone_and_code_alone_pass(repo: Path) -> None:
    for name in (
        ".golangci.yml",
        ".vale.ini",
        "rules/lint/tests/test_check_lint_baselines.py",
    ):
        write(repo, name, "a: 1\n")
    write(repo, "main.go", "package main\n")
    base = commit(repo)
    write(repo, ".golangci.yml", "a: 2\n")
    write(repo, ".vale.ini", "a: 2\n")
    write(repo, "rules/lint/tests/test_check_lint_baselines.py", "a: 2\n")
    settings_only = commit(repo)
    assert check(repo, base, settings_only) == []
    write(repo, "main.go", "package main\n\nfunc a() {}\n")
    assert check(repo, settings_only, commit(repo)) == []


GOLANGCI = (
    "version: \"2\"\nlinters:\n  exclusions:\n    paths: ['^vendor/']\n    rules:\n"
    "      # Reason: a\n      - path: '^a/'\n        linters: [forbidigo]\n"
    "      - path: '^b/'\n        linters: [depguard]\n"
    "      # Reason: c\n      - path: '^c/'\n        linters: [gosmopolitan]\n"
)
SECOND = "      - path: '^b/'\n        linters: [depguard]\n"
FIRST = "      # Reason: a\n      - path: '^a/'\n        linters: [forbidigo]\n"
THIRD = "      # Reason: c\n      - path: '^c/'\n        linters: [gosmopolitan]\n"
NEW_RULE = "      - path: '^d/'\n        linters: [errcheck]\n"


@pytest.mark.parametrize("path", [".golangci.yml", "rules/go/.golangci.yml"])
@pytest.mark.parametrize(
    ("after", "refused"),
    [
        (GOLANGCI.replace(SECOND, ""), False),
        (GOLANGCI.replace(FIRST, ""), False),
        (GOLANGCI.replace(THIRD, "").replace(SECOND, ""), False),
        (GOLANGCI + NEW_RULE, True),
        (GOLANGCI.replace("'^b/'", "'^bb/'"), True),
        (GOLANGCI.replace("[depguard]", "[depguard, errcheck]"), True),
        (
            GOLANGCI.replace(SECOND, "").replace("['^vendor/']", "['^vendor/', '^x/']"),
            True,
        ),
        (GOLANGCI.replace('version: "2"', 'version: "2"\n# new'), True),
        # A rule with a line that moved, even one that is only indented.
        (GOLANGCI.replace(SECOND, SECOND + "  # x\n"), True),
        # The comment of a deleted rule stays behind and joins the next rule.
        (GOLANGCI.replace(FIRST, "      # Reason: a\n"), True),
    ],
)
def test_exclusion_rules_may_shrink_beside_code(
    repo: Path, path: str, after: str, refused: bool
) -> None:
    """A rule can go with its code, but nothing else in the file may change."""
    write(repo, path, GOLANGCI)
    base = commit(repo)
    write(repo, path, after)
    write(repo, "main.go", "package main\n")
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused
    assert not errors or errors[0] == f"settings go alone: {path}"


PYPROJECT_IGNORES = (
    '[tool.ruff.lint.per-file-ignores]\n"a.py" = ["S101"]\n'
    '[[tool.importlinter.contracts]]\nignore_imports = ["a -> b"]\n'
)


@pytest.mark.parametrize(
    ("after", "refused"),
    [
        (PYPROJECT_IGNORES.replace('["S101"]', '["S101", "T201"]'), True),
        (
            PYPROJECT_IGNORES.replace(
                '"a.py" = ["S101"]', '"a.py" = ["S101"]\n"b.py" = ["T201"]'
            ),
            True,
        ),
        (PYPROJECT_IGNORES.replace('["a -> b"]', '["a -> b", "c -> d"]'), True),
        # Swapping one entry for another, or one list shrinking while another grows.
        (PYPROJECT_IGNORES.replace('"S101"', '"T201"'), True),
        (
            PYPROJECT_IGNORES.replace('["S101"]', "[]").replace(
                '["a -> b"]', '["a -> b", "c -> d"]'
            ),
            True,
        ),
        (PYPROJECT_IGNORES.replace('["S101"]', "[]"), False),
        (PYPROJECT_IGNORES.replace('["a -> b"]', "[]"), False),
        (PYPROJECT_IGNORES + '[project]\nname = "x"\n', False),
    ],
)
def test_ignores_of_a_pyproject_may_shrink_beside_code(
    repo: Path, after: str, refused: bool
) -> None:
    write(repo, "pyproject.toml", PYPROJECT_IGNORES)
    base = commit(repo)
    write(repo, "pyproject.toml", after)
    write(repo, "main.go", "package main\n")
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused
    assert not errors or errors[0] == "settings go alone: pyproject.toml"


def test_rules_at_other_indents_may_not_change_beside_code(repo: Path) -> None:
    before = GOLANGCI.replace("\n      ", "\n        ")
    write(repo, ".golangci.yml", before)
    base = commit(repo)
    write(repo, ".golangci.yml", before + NEW_RULE.replace("      ", "        "))
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo))[0] == "settings go alone: .golangci.yml"


def test_a_shrunk_golangci_file_and_another_setting_pass_alone(repo: Path) -> None:
    write(repo, ".golangci.yml", GOLANGCI)
    write(repo, ".vale.ini", "a: 1\n")
    base = commit(repo)
    write(repo, ".golangci.yml", GOLANGCI.replace(SECOND, ""))
    write(repo, ".vale.ini", "a: 2\n")
    assert check(repo, base, commit(repo)) == []


RELEASES = "https://github.com/errata-ai"
GOOGLE = f"{RELEASES}/Google/releases/download/v0.7.2/Google.zip"
PROSELINT = f"{RELEASES}/proselint/releases/download/v0.4.1/proselint.zip"
VALE_INI = (
    "StylesPath = .vale\nMinAlertLevel = warning\n"
    f"Packages = \\\n  {GOOGLE}, \\\n  {PROSELINT}\n\n"
    "[*.md]\nBasedOnStyles = Google\nGoogle.We = error\n"
)
BUMPED_GOOGLE = GOOGLE.replace("v0.7.2", "v0.8.0")
BUMPED_PROSELINT = PROSELINT.replace("v0.4.1", "v0.10.0")
BUMPED = VALE_INI.replace(GOOGLE, BUMPED_GOOGLE).replace(PROSELINT, BUMPED_PROSELINT)


@pytest.mark.parametrize(
    ("after", "refused"),
    [
        (BUMPED, False),
        (BUMPED + "Google.Will = NO\n", True),
        (BUMPED.replace("= error", "= warning"), True),
        (BUMPED.replace("[*.md]", "[docs/*.md]"), True),
        (BUMPED.replace("errata-ai/Google", "other/Google"), True),
        (BUMPED.replace("errata-ai/Google", "errata-ai/Other"), True),
        (BUMPED.replace("Google.zip", "Other.zip"), True),
        (BUMPED.replace("github.com", "example.com", 1), True),
        (BUMPED.replace("v0.8.0", "latest"), True),
        (BUMPED.replace("v0.8.0", "v0.8.0/../other"), True),
        # A package that's gone, one that's new, and two that changed places.
        (BUMPED.replace(f", \\\n  {BUMPED_PROSELINT}", ""), True),
        (BUMPED.replace("\n\n[", f", \\\n  {GOOGLE}\n\n["), True),
        (
            BUMPED.replace(BUMPED_GOOGLE, "first")
            .replace(BUMPED_PROSELINT, BUMPED_GOOGLE)
            .replace("first", BUMPED_PROSELINT),
            True,
        ),
    ],
)
def test_only_package_versions_of_vale_may_change_beside_code(
    repo: Path, after: str, refused: bool
) -> None:
    modules = ("MODULE.bazel", "rules/MODULE.bazel")
    write(repo, ".vale.ini", VALE_INI)
    for module in modules:
        write(repo, module, f'url = "{GOOGLE}"\n')
    base = commit(repo)
    write(repo, ".vale.ini", after)
    for module in modules:
        write(repo, module, f'url = "{BUMPED_GOOGLE}"\n')
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused
    assert not errors or errors[0] == "settings go alone: .vale.ini"


def test_a_new_pyproject_with_ignores_goes_alone(repo: Path) -> None:
    write(repo, "main.go", "package main\n")
    base = commit(repo)
    write(repo, "pyproject.toml", PYPROJECT_IGNORES)
    write(repo, "main.go", "package main\n\nfunc a() {}\n")
    errors = check(repo, base, commit(repo))
    assert errors[0] == "settings go alone: pyproject.toml"


RUFF = (
    '[project]\nname = "x"\n'
    '[tool.ruff.lint]\nselect = ["E", "F"]\nignore = ["E501"]\n'
    "[tool.ruff.lint.mccabe]\nmax-complexity = 10\n"
    '[tool.ruff.lint.extend-per-file-ignores]\n"a.py" = ["S101"]\n'
    '[[tool.importlinter.contracts]]\nid = "api"\nname = "api"\n'
    'ignore_imports = ["a -> b"]\n'
    '[[tool.importlinter.contracts]]\nname = "api"\nignore_imports = []\n'
)


@pytest.mark.parametrize(
    ("after", "refused"),
    [
        # Reviewer's examples: a global ignore, and the extend- spelling.
        (RUFF.replace('ignore = ["E501"]', 'ignore = ["E501", "F401"]'), True),
        (RUFF.replace('"a.py" = ["S101"]', '"a.py" = ["S101", "F401"]'), True),
        (
            RUFF.replace('"a.py" = ["S101"]', '"a.py" = ["S101"]\n"b.py" = ["F401"]'),
            True,
        ),
        # Two contracts with the same name don't hide each other.
        (RUFF.replace("ignore_imports = []", 'ignore_imports = ["c -> d"]'), True),
        (RUFF.replace('["a -> b"]', '["a -> b", "c -> d"]'), True),
        # Other ways to switch a rule off.
        (RUFF.replace('["E", "F"]', '["E"]'), True),
        (RUFF.replace("max-complexity = 10", "max-complexity = 11"), True),
        (RUFF.replace("max-complexity = 10\n", ""), True),
        (RUFF + '[[tool.importlinter.contracts]]\nname = "new"\n', True),
        (RUFF.replace("[tool.ruff.lint.mccabe]\nmax-complexity = 10\n", ""), True),
        (RUFF.replace('ignore = ["E501"]', 'extend-ignore = ["E501"]'), True),
        # Fewer ignores, and changes outside the linters, pass.
        (RUFF.replace('ignore = ["E501"]', "ignore = []"), False),
        (RUFF.replace('["a -> b"]', "[]"), False),
        (RUFF.replace('name = "x"', 'name = "y"'), False),
        (RUFF + "[tool.uv]\nx = 1\n", False),
    ],
)
def test_every_way_to_switch_a_rule_off_in_a_pyproject_goes_alone(
    repo: Path, after: str, refused: bool
) -> None:
    write(repo, "pyproject.toml", RUFF)
    base = commit(repo)
    write(repo, "pyproject.toml", after)
    write(repo, "main.go", "package main\n")
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused
    assert not errors or errors[0] == "settings go alone: pyproject.toml"


def test_a_rule_may_go_at_any_indent_but_only_under_exclusions(repo: Path) -> None:
    nested = (
        "linters:\n  settings:\n    revive:\n      rules:\n"
        "        - name: a\n        - name: b\n"
    )
    write(repo, ".golangci.yml", nested)
    base = commit(repo)
    write(repo, ".golangci.yml", nested.replace("        - name: b\n", ""))
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo))[0] == "settings go alone: .golangci.yml"


def test_deleting_a_rule_passes_at_a_deeper_indent(repo: Path) -> None:
    text = (
        "linters:\n  exclusions:\n        rules:\n"
        "            - path: a\n              linters: [x]\n"
        "            - path: b\n              linters: [y]\n"
    )
    write(repo, ".golangci.yml", text)
    base = commit(repo)
    write(
        repo,
        ".golangci.yml",
        text.replace("            - path: b\n              linters: [y]\n", ""),
    )
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo)) == []


def test_an_empty_select_added_beside_code_goes_alone(repo: Path) -> None:
    """An absent list means the defaults, and an empty one switches them off."""
    base_text = '[project]\nname = "x"\n[tool.ruff.lint]\nignore = ["E501"]\n'
    write(repo, "pyproject.toml", base_text)
    base = commit(repo)
    write(repo, "pyproject.toml", base_text + "select = []\n")
    write(repo, "main.go", "package main\n")
    errors = check(repo, base, commit(repo))
    assert errors[0] == "settings go alone: pyproject.toml"


ALIGNED = (
    'version: "2"\nlinters:\n  exclusions:\n    rules:\n'
    "    # Reason: a\n    - path: '^a/'\n      linters: [forbidigo]\n"
    "    - path: '^b/'\n      linters: [depguard]\n"
    "    # Reason: c\n    - path: '^c/'\n      linters: [gosmopolitan]\n"
)


@pytest.mark.parametrize(
    ("drop", "refused"),
    [
        ("    - path: '^b/'\n      linters: [depguard]\n", False),
        ("    # Reason: a\n    - path: '^a/'\n      linters: [forbidigo]\n", False),
        ("    # Reason: c\n    - path: '^c/'\n      linters: [gosmopolitan]\n", False),
        ("    # Reason: a\n", True),
    ],
)
def test_a_rule_whose_dashes_align_with_rules_may_go(
    repo: Path, drop: str, refused: bool
) -> None:
    """The dashes of a list may sit at the indent of its key, as in YAML."""
    write(repo, ".golangci.yml", ALIGNED)
    base = commit(repo)
    write(repo, ".golangci.yml", ALIGNED.replace(drop, ""))
    write(repo, "main.go", "package main\n")
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused


@pytest.mark.parametrize("blank", ["\n", ""])
@pytest.mark.parametrize("aligned", [True, False])
def test_the_last_rule_may_go_with_or_without_the_blank_line_after_it(
    repo: Path, aligned: bool, blank: str
) -> None:
    dash = "    " if aligned else "      "
    cont = dash + "  "
    head = 'version: "2"\nlinters:\n  exclusions:\n    rules:\n'
    rule_a = f"{dash}- path: '^a/'\n{cont}linters: [forbidigo]\n"
    rule_b = f"{dash}- path: '^b/'\n{cont}linters: [depguard]\n"
    tail = "    paths: ['^vendor/']\n"
    write(repo, ".golangci.yml", head + rule_a + rule_b + "\n" + tail)
    base = commit(repo)
    write(repo, ".golangci.yml", head + rule_a + blank + tail)
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo)) == []


# A comment on a line of its own, and one behind code. Both are about a line of Go.
ABOVE = f"//nolint:gosec // {GOOD_REASON}"
BEHIND = "//nolint:errcheck // caller already checks this error for us"
STATE = 'import "example.com/app/internal/domain/secrets"\n'
OLD_GO = (
    f"package old\n{STATE}\n{ABOVE}\nvar a secrets.State\n\nfunc f() {{\n"
    f"\tdefer r.Close() {BEHIND}\n}}\n"
)
OLD_PATH = "internal/domain/a.go"
NEW_PATH = "internal/platform/a.go"


def change(repo: Path, files: Mapping[str, str | None]) -> list[str]:
    """Commit `files` on top of the last commit, and check that commit."""
    base = git_output(repo, "rev-parse", "HEAD").decode().strip()
    for name, content in files.items():
        if content is None:
            (repo / name).unlink()
        else:
            write(repo, name, content)
    return check(repo, base, commit(repo))


@pytest.fixture
def old(repo: Path) -> Path:
    write(repo, OLD_PATH, OLD_GO)
    commit(repo)
    return repo


@pytest.mark.parametrize(
    "folder",
    [
        "internal/modules/secrets",
        "internal/platform",
        "internal/httpapi",
        "internal/guestclient",
        "sdk/go",
        "cmd/afakt-watchdog-next",
        "cmd/afakt-entrypoint",
        "test/e2e/afakt-watchdog-next",
    ],
)
def test_copy_passes(old: Path, folder: str) -> None:
    assert change(old, {f"{folder}/a.go": OLD_GO}) == []


@pytest.mark.parametrize(
    "content",
    [
        # The package of the name went away, came, or got another name.
        OLD_GO.replace("secrets.State", "State"),
        OLD_GO.replace("domain/secrets", "domain/keys").replace("secrets.", "keys."),
        OLD_GO.replace(STATE, 'import s "example.com/app/secrets"\n').replace(
            "secrets.State", "s.State"
        ),
        # Spaces, blank lines, and other comments don't count.
        OLD_GO.replace("var a ", "// State of the run.\n\nvar  a\t").replace(
            "\tdefer r.Close() ", "  defer r.Close()   "
        ),
    ],
)
def test_copy_with_the_same_line_passes(old: Path, content: str) -> None:
    assert change(old, {NEW_PATH: content}) == []


@pytest.mark.parametrize(
    ("path", "content"),
    [
        ("internal/app/b.go", OLD_GO),
        ("cmd/afakt-watchdog/b.go", OLD_GO),
        ("cmd/afakt-entrypointx/b.go", OLD_GO),
        ("cmd/afakt/watchdog-next/b.go", OLD_GO),
        ("test/e2e/afakt-watchdog/b.go", OLD_GO),
        ("test/integration/api-next/b.go", OLD_GO),
        ("internal/platformx/b.go", OLD_GO),
        (NEW_PATH, OLD_GO.replace("var a ", "var b ")),
        (NEW_PATH, OLD_GO.replace("r.Close", "w.Close")),
        (NEW_PATH, OLD_GO.replace("secrets.State", "other.State")),
    ],
)
def test_other_comment_is_not_a_copy(old: Path, path: str, content: str) -> None:
    errors = change(old, {path: content})
    assert errors[0].startswith("suppressions grew from 2 to ")
    assert f"new: {path}:" in errors[1]


def test_second_copy_fails(old: Path) -> None:
    errors = change(old, {NEW_PATH: OLD_GO, "sdk/a.go": OLD_GO})
    assert errors[:2] == [
        "suppressions grew from 2 to 4 (one in, one out)",
        (
            "new: sdk/a.go:4 nolint (duplicate reason); "
            "sdk/a.go:8 nolint (duplicate reason)"
        ),
    ]


def test_second_copy_of_a_merged_copy_fails(old: Path) -> None:
    assert change(old, {NEW_PATH: OLD_GO}) == []
    errors = change(old, {"internal/modules/b/a.go": OLD_GO})
    assert errors[0] == "suppressions grew from 2 to 4 (one in, one out)"
    assert "internal/modules/b/a.go:4" in errors[1]


def test_each_old_comment_covers_one_copy(repo: Path) -> None:
    write(repo, OLD_PATH, OLD_GO)
    write(repo, "internal/domain/b.go", OLD_GO)
    commit(repo)
    assert change(repo, {NEW_PATH: OLD_GO, "sdk/a.go": OLD_GO}) == []
    errors = change(repo, {"sdk/b.go": OLD_GO})
    assert errors[0] == "suppressions grew from 4 to 6 (one in, one out)"


def test_new_comment_in_the_new_tree_needs_one_out(old: Path) -> None:
    own = "//nolint:mnd // the protocol fixes this number of bytes\nvar n = 4\n"
    errors = change(old, {NEW_PATH: f"{OLD_GO}{own}"})
    assert errors[:2] == [
        "suppressions grew from 2 to 3 (one in, one out)",
        f"new: {NEW_PATH}:10 nolint",
    ]
    only_first = OLD_GO.replace(f" {BEHIND}", "")
    assert change(old, {NEW_PATH: f"{only_first}{own}", OLD_PATH: only_first}) == []


def test_removed_copy_makes_no_room(old: Path) -> None:
    other = "x = 1  # noqa: S603  # fixed command takes no user input\n"
    assert change(old, {NEW_PATH: OLD_GO}) == []
    errors = change(old, {NEW_PATH: None, "a.py": other})
    assert errors[0] == "suppressions grew from 2 to 3 (one in, one out)"


def test_changed_line_beside_a_merged_copy_passes(old: Path) -> None:
    assert change(old, {NEW_PATH: OLD_GO}) == []
    assert change(old, {NEW_PATH: OLD_GO.replace("var a ", "var b ")}) == []
    assert change(old, {NEW_PATH: OLD_GO}) == []
    assert change(old, {OLD_PATH: OLD_GO.replace("var a ", "var b ")}) == []


def test_copy_beside_a_changed_line_of_another_passes(repo: Path) -> None:
    other = OLD_GO.replace("var a ", "var b ")
    write(repo, OLD_PATH, OLD_GO)
    write(repo, "internal/domain/b.go", other)
    commit(repo)
    assert change(repo, {NEW_PATH: OLD_GO}) == []
    changed = OLD_GO.replace("var a ", "var c ")
    assert change(repo, {NEW_PATH: changed, "sdk/b.go": other}) == []


def test_copy_passes_when_the_old_line_changes_too(old: Path) -> None:
    changed = OLD_GO.replace("var a ", "var b ")
    assert change(old, {NEW_PATH: OLD_GO, OLD_PATH: changed}) == []


@pytest.mark.parametrize("merged", [True, False])
def test_deleting_the_original_passes(old: Path, *, merged: bool) -> None:
    if merged:
        assert change(old, {NEW_PATH: OLD_GO}) == []
        assert change(old, {OLD_PATH: None}) == []
    else:
        assert change(old, {NEW_PATH: OLD_GO, OLD_PATH: None}) == []
    # The number is now what the new tree has, so one more needs one out.
    own = "x = 1  # noqa: S603  # fixed command takes no user input\n"
    errors = change(old, {"a.py": own})
    assert errors[0] == "suppressions grew from 2 to 3 (one in, one out)"


def test_moving_one_of_two_alike_makes_no_room(repo: Path) -> None:
    write(repo, OLD_PATH, OLD_GO)
    write(repo, "internal/domain/b.go", OLD_GO.replace("var a ", "var b "))
    commit(repo)
    own = "x = 1  # noqa: S603  # fixed command takes no user input\n"
    errors = change(repo, {NEW_PATH: OLD_GO, OLD_PATH: None, "a.py": own})
    assert errors[0] == "suppressions grew from 4 to 5 (one in, one out)"


@pytest.mark.parametrize(
    ("name", "content"),
    [
        ("a.py", f"# ruff: ignore[S404]  # {GOOD_REASON}\n\n# Text.\nimport os\n"),
        ("a.py", f"x = 1  # noqa: S603  # {GOOD_REASON}\n"),
        ("BUILD.bazel", f"# buildifier: disable=print  # {GOOD_REASON}\nprint(1)\n"),
        ("a.md", f"<!-- vale Google.Quotes = NO -- {GOOD_REASON} -->\nSome text.\n"),
        ("a.ts", f"/* eslint-disable no-console -- {GOOD_REASON} */\nlog();\n"),
    ],
)
def test_copy_in_another_language(repo: Path, name: str, content: str) -> None:
    write(repo, f"rules/{name}", content)
    commit(repo)
    assert change(repo, {f"sdk/{name}": content}) == []
    other = content.replace("import os", "import re").replace("x = 1", "x = 2")
    other = other.replace("print(1)", "print(2)").replace("Some", "Other")
    errors = change(repo, {f"sdk/b/{name}": other.replace("log()", "warn()")})
    assert errors[0].startswith("suppressions grew from 1 to 2")


# Old code without comments, with a short line and a long one.
SHORT = "\tfor {\n"
LONG = "\t\tvalue := strings.TrimSpace(input.Header.Name)\n"
CODE = f"package old\n\nfunc f() {{\n{SHORT}{LONG}\t}}\n}}\n"


def noted(line: str, reason: str = GOOD_REASON) -> str:
    """Put a new comment above a line of code."""
    return f"//nolint:mnd // {reason}\n{line}"


@pytest.fixture
def plain(repo: Path) -> Path:
    write(repo, OLD_PATH, CODE)
    commit(repo)
    return repo


@pytest.mark.parametrize(
    ("path", "content"),
    [
        (NEW_PATH, CODE.replace(SHORT, noted(SHORT))),
        (NEW_PATH, CODE.replace(LONG, noted(LONG))),
        ("sdk/go/renamed.go", noted(LONG)),
        (NEW_PATH, f"{LONG.rstrip()} //nolint:mnd // {GOOD_REASON}\n"),
        (NEW_PATH, CODE.replace(SHORT, noted("  for{\n"))),
    ],
)
def test_new_comment_on_moved_code_passes(plain: Path, path: str, content: str) -> None:
    assert change(plain, {path: content}) == []


@pytest.mark.parametrize(
    ("path", "content"),
    [
        (NEW_PATH, noted(LONG.replace("Name", "Kind"))),
        (NEW_PATH, noted("\tfor range 3 {\n")),
        ("internal/platform/renamed.go", noted(SHORT)),
        ("internal/platform/a.sh", f"# shellcheck disable=SC2086  # {GOOD_REASON}\n"),
        ("internal/app/a.go", noted(LONG)),
        ("cmd/afakt/a.go", noted(SHORT)),
        ("test/e2e/afakt-watchdog-next/a.go", noted("\tfor range 3 {\n")),
    ],
)
def test_new_comment_on_other_code_fails(plain: Path, path: str, content: str) -> None:
    errors = change(plain, {path: content})
    assert errors[0] == "suppressions grew from 0 to 1 (one in, one out)"
    assert errors[1].startswith(f"new: {path}:1 ")


@pytest.mark.parametrize("merged", [True, False])
def test_line_covers_as_often_as_the_old_code_has_it(
    plain: Path, *, merged: bool
) -> None:
    first = {NEW_PATH: noted(LONG)}
    second = {"sdk/a.go": noted(LONG, "the peer sends this header with padding")}
    if merged:
        assert change(plain, first) == []
    errors = change(plain, second if merged else first | second)
    assert errors[:2] == [
        "suppressions grew from 0 to 1 (one in, one out)",
        "new: sdk/a.go:1 nolint",
    ]


def test_line_that_the_old_code_has_twice_covers_two(plain: Path) -> None:
    write(plain, "internal/domain/b.go", LONG)
    commit(plain)
    second = noted(LONG, "the peer sends this header with padding")
    assert change(plain, {NEW_PATH: noted(LONG), "sdk/a.go": second}) == []


@pytest.mark.parametrize(
    ("reason", "expected"),
    [("too short", "reason has 2 words, need 5-12"), (GOOD_REASON, "duplicate reason")],
)
def test_comment_on_moved_code_needs_its_own_reason(
    plain: Path, reason: str, expected: str
) -> None:
    own = f"x = 1  # noqa: S603  # {GOOD_REASON}\n"
    write(plain, "a.py", own)
    commit(plain)
    errors = change(plain, {NEW_PATH: noted(LONG, reason)})
    assert errors[0] == f"new: {NEW_PATH}:1 nolint ({expected})"


def test_removed_comment_on_moved_code_makes_no_room(plain: Path) -> None:
    other = "x = 1  # noqa: S603  # fixed command takes no user input\n"
    assert change(plain, {NEW_PATH: noted(LONG)}) == []
    errors = change(plain, {NEW_PATH: LONG, "a.py": other})
    assert errors[0] == "suppressions grew from 0 to 1 (one in, one out)"


def test_counted_comment_does_not_take_a_freed_line(plain: Path) -> None:
    second = noted(LONG, "the peer sends this header with padding")
    write(plain, NEW_PATH, noted(LONG))
    write(plain, "sdk/a.go", second)
    commit(plain)
    other = "x = 1  # noqa: S603  # fixed command takes no user input\n"
    errors = change(plain, {NEW_PATH: None, "a.py": other})
    assert errors[0] == "suppressions grew from 1 to 2 (one in, one out)"


def test_changed_line_under_a_merged_comment_fails(plain: Path) -> None:
    assert change(plain, {NEW_PATH: noted(LONG)}) == []
    errors = change(plain, {NEW_PATH: noted(LONG.replace("Name", "Kind"))})
    assert errors[:2] == [
        "suppressions grew from 0 to 1 (one in, one out)",
        f"new: {NEW_PATH}:1 nolint",
    ]


@pytest.mark.parametrize("merged", [True, False])
def test_deleting_the_old_code_under_moved_comments_passes(
    plain: Path, *, merged: bool
) -> None:
    if merged:
        assert change(plain, {NEW_PATH: noted(LONG)}) == []
        assert change(plain, {OLD_PATH: None}) == []
    else:
        assert change(plain, {NEW_PATH: noted(LONG), OLD_PATH: None}) == []
    assert change(plain, {"a.py": "x = 1\n"}) == []
