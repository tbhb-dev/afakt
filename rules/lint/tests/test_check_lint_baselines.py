# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

import sys
lazy from pathlib import Path

import pytest

from lint.check_lint_baselines import check, main, scan_suppressions
from lint.private.git_read import git_output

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


SETTING_FILES = [
    "design/biome.json",
    "design/tsconfig.json",
    ".editorconfig",
    "REUSE.toml",
    "rules/.markdown-links.toml",
    ".pre-commit-config.yaml",
    ".vale/alerts.txt",
    "rules/lint/ast_grep/rules/efficiency/sgconfig.yml",
    "rules/lint/ast_grep/rules/efficiency/rules/efficiency-001-go.yml",
    "rules/lint/private/git_read.py",
    "rules/lint/private/instruction_budgets.py",
    "ci/run/lint_baselines.sh",
    ".golangci.yml",
    "rules/go/.golangci.yml",
    "nogo_config.json",
    ".vale.ini",
    ".vale/afakt/Acronyms.yml",
    ".rumdl.toml",
    "pyproject.toml",
    "rules/lint/gitleaks/base.toml",
    "rules/check_lint_baselines.py",
    "rules/lint/check_lint_baselines.py",
]
OTHER_FILES = [
    "main.go",
    "rules/lint/cspell_advisory.py",
    ".vale/accept.txt",
    "rules/python/e2e/single/pyproject.toml",
    "rules/lint/tests/test_other.py",
]


@pytest.mark.parametrize("setting", SETTING_FILES)
@pytest.mark.parametrize("other", OTHER_FILES)
def test_settings_go_alone(repo: Path, setting: str, other: str) -> None:
    """Any change of a setting, however small, refuses other files beside it."""
    write(repo, setting, "[tool.ruff]\nx = 1\n")
    write(repo, other, "x = 1\n")
    base = commit(repo)
    write(repo, setting, "[tool.ruff]\nx = 2\n")
    write(repo, other, "x = 2\n")
    errors = check(repo, base, commit(repo))
    assert errors[0].startswith(f"settings go alone: {setting}")
    assert len(errors) <= MAX_LINES


ARCH = "components:\n  a: {in: a}\ndeps:\n  a: {mayDependOn: [b]}\n"


def test_architecture_permissions_go_with_code(repo: Path) -> None:
    write(repo, ".go-arch-lint.yml", ARCH)
    base = commit(repo)
    write(repo, ".go-arch-lint.yml", ARCH.replace("[b]", "[b, c]"))
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo)) == []


@pytest.mark.parametrize(
    "after",
    [
        ARCH.replace("mayDependOn: [b]", "anyProjectDeps: true"),
        ARCH.replace("mayDependOn: [b]", "mayDependOn: [b], anyVendorDeps: true"),
        "allow:\n  depOnAnyVendor: true\n" + ARCH,
        "excludeFiles:\n  - x\n" + ARCH,
        "commonComponents:\n  - a\n" + ARCH,
        None,
    ],
)
def test_switching_the_architecture_check_off_goes_alone(
    repo: Path, after: str | None
) -> None:
    write(repo, ".go-arch-lint.yml", ARCH)
    base = commit(repo)
    if after is None:
        (repo / ".go-arch-lint.yml").unlink()
    else:
        write(repo, ".go-arch-lint.yml", after)
    write(repo, "main.go", "package main\n")
    assert check(repo, base, commit(repo))[0] == "settings go alone: .go-arch-lint.yml"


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


PYPROJECT = '[project]\ndependencies = ["a==1"]\n[tool.uv]\nx = 1\n[tool.ruff]\nx = 1\n'


@pytest.mark.parametrize(
    ("after", "refused"),
    [
        (PYPROJECT.replace("a==1", "a==2"), False),
        (PYPROJECT.replace("[tool.uv]\nx = 1", "[tool.uv]\nx = 2"), False),
        (PYPROJECT.replace("[tool.ruff]\nx = 1", "[tool.ruff]\nx = 2"), True),
        (None, True),
    ],
)
def test_pyproject_is_a_setting_only_in_its_linter_tables(
    repo: Path, after: str | None, refused: bool
) -> None:
    """A dependency update changes pyproject.toml and uv.lock, and is no setting."""
    write(repo, "pyproject.toml", PYPROJECT)
    write(repo, "uv.lock", "1\n")
    base = commit(repo)
    if after is None:
        (repo / "pyproject.toml").unlink()
    else:
        write(repo, "pyproject.toml", after)
    write(repo, "uv.lock", "2\n")
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused
    assert not errors or errors[0] == "settings go alone: pyproject.toml"


@pytest.mark.parametrize(
    "path",
    [
        ".rylignore",
        "rules/go/.bazelignore",
        "test/layers/exceptions.yaml",
        "test/systems/exceptions.yaml",
        "test/lint/unused.txt",
        "ci/workflows/outside-bazel.yml",
    ],
)
@pytest.mark.parametrize(
    ("after", "refused"),
    [("a\nb\nc\n", True), ("a\nb\n", False), ("a\nz\n", False), ("a\n", False)],
)
def test_only_a_longer_list_of_exceptions_goes_alone(
    repo: Path, path: str, after: str, refused: bool
) -> None:
    write(repo, path, "a\nb\n")
    base = commit(repo)
    write(repo, path, after)
    write(repo, "main.go", "package main\n")
    errors = check(repo, base, commit(repo))
    assert bool(errors) == refused
    assert not errors or errors[0] == f"settings go alone: {path}"
