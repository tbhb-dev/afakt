# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

import argparse
import os
import subprocess
import sys
from pathlib import Path

import pytest

from lint.private import check_vale_files as checker

GIT_ENV = {
    "GIT_AUTHOR_NAME": "Test",
    "GIT_AUTHOR_EMAIL": "test@example.invalid",
    "GIT_COMMITTER_NAME": "Test",
    "GIT_COMMITTER_EMAIL": "test@example.invalid",
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "PATH": os.environ["PATH"],
}
INCLUDES = (
    "*.md",
    "*.mdx",
    "docs/src/constraints/*.yaml",
    "docs/src/needs/*.yaml",
    "docs/src/requirements/*.yaml",
)
ZERO_SHA = "0" * 40


def _git(repo: Path, *args: str) -> str:
    completed = subprocess.run(
        ["git", *args],
        cwd=repo,
        env=GIT_ENV,
        check=True,
        capture_output=True,
        text=True,
    )
    return completed.stdout.strip()


def _commit(repo: Path, message: str) -> str:
    _git(repo, "add", "-A")
    _git(repo, "commit", "-q", "-m", message)
    return _git(repo, "rev-parse", "HEAD")


def _write(repo: Path, rel_path: str, content: str) -> Path:
    path = repo / rel_path
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")
    return path


def _make_runfiles(tmp_path: Path, vale_sh_body: str | None = None) -> Path:
    runfiles = tmp_path / "runfiles"
    _write(runfiles, "words.txt", "workerd\n")
    _write(runfiles, "accept.txt", "afakt\n")
    _write(runfiles, "pkg/Google.zip", "zipdata")
    body = vale_sh_body or (
        "#!/usr/bin/env bash\n"
        "set -euo pipefail\n"
        'printf "PWD=%s\\n" "$PWD"\n'
        'printf "TEST_TMPDIR=%s\\n" "$TEST_TMPDIR"\n'
        'printf "XDG_CACHE_HOME=%s\\n" "$XDG_CACHE_HOME"\n'
        'printf "ARGS=%s\\n" "$*"\n'
        'find . -type f | LC_ALL=C sort | sed "s/^/FILE=/"\n'
        "if [[ -f .vale/alerts.txt ]]; then\n"
        '  sed "s/^/BASELINE=/" .vale/alerts.txt\n'
        "fi\n"
        'exit "${STUB_EXIT:-0}"\n'
    )
    vale_sh = _write(runfiles, "vale.sh", body)
    vale_sh.chmod(0o755)
    return runfiles


def _make_args(
    runfiles: Path,
    files: list[str] | None = None,
    *,
    baseline: str = ".vale/alerts.txt",
) -> argparse.Namespace:
    argv = [
        "--runfiles",
        str(runfiles),
        "--vale-sh",
        "vale.sh",
        "--config",
        ".vale.ini",
        "--styles",
        ".vale",
        "--words",
        "words.txt",
        "--accept",
        "accept.txt",
        "--package",
        "vale/packages/000/Google.zip=pkg/Google.zip",
    ]
    if baseline:
        argv.extend(["--baseline", baseline])
    for pattern in INCLUDES:
        argv.extend(["--include", pattern])
    if files:
        argv.extend(["--", *files])
    return checker.parse_args(argv)


def _init_repo(tmp_path: Path) -> Path:
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-q", "-b", "main")
    _write(repo, ".vale.ini", "StylesPath = .vale\n")
    _write(repo, ".vale/project/Rule.yml", "extends: existence\n")
    _write(repo, ".vale/Google/Excluded.yml", "excluded\n")
    _write(repo, ".vale/alerts.txt", "# header\n2 a.md\n5 b.md\n")
    _write(repo, "a.md", "alpha\n")
    _write(repo, "b.md", "beta\n")
    _commit(repo, "init")
    return repo


@pytest.mark.parametrize(
    ("ref", "expected"),
    [
        ("", False),
        ("0" * 40, True),
        ("0" * 64, True),
        ("0" * 39 + "a", False),
        ("HEAD", False),
    ],
)
def test_is_zero_ref(ref: str, expected: bool) -> None:
    assert checker.is_zero_ref(ref) is expected


@pytest.mark.parametrize(
    ("path", "expected"),
    [
        ("README.md", True),
        ("docs/guide.mdx", True),
        ("docs/src/requirements/supervisor/key.yaml", True),
        ("docs/src/constraints/limit.yaml", True),
        ("docs/src/needs/goal.yaml", True),
        ("docs/other.yaml", False),
        ("README.MD", False),
        ("script.py", False),
    ],
)
def test_matches_include(path: str, expected: bool) -> None:
    assert checker.matches_include(path, INCLUDES) is expected


def test_select_pages_excludes_and_deduplicates() -> None:
    candidates = [
        "README.md",
        "README.md",
        ".vale/Google/README.md",
        ".vale/ai-tells-experimental/note.md",
        ".bazel-cache/page.md",
        "bazel-bin/page.md",
        "tmp/note.md",
        "vendor/mod/README.md",
        ".mise/note.md",
        "rules/repo/baseline/files/README.md",
        "rules/repo/baseline/kinds/go/README.md",
        "rules/repo/baseline/visibility/private/README.md",
        "rules/repo/baseline/seed/go/README.md",
        ".worktrees/other/README.md",
        "pkg/testdata/bad.md",
        "mutants/README.md",
        "other.yaml",
        "docs/src/requirements/area/item.yaml",
        "docs/keep with spaces.md",
    ]
    assert checker.select_pages(candidates, INCLUDES) == [
        "README.md",
        "docs/src/requirements/area/item.yaml",
        "docs/keep with spaces.md",
    ]


def test_filter_baseline_keeps_only_matching_pages_and_duplicates() -> None:
    text = (
        "# comment\n"
        "\n"
        "not a baseline line\n"
        "2 keep.md\r\n"
        "4 other.md\n"
        "1 keep.md\n"
        "3 docs/with spaces.md\n"
    )
    assert checker.filter_baseline(text, {"keep.md", "docs/with spaces.md"}) == (
        "2 keep.md\n1 keep.md\n3 docs/with spaces.md\n"
    )
    assert checker.filter_baseline(text, set()) == ""


def test_parse_diff_raw_z() -> None:
    data = (
        b":000000 100644 0000 1111 A\0new file.md\0"
        b":100644 000000 1111 0000 D\0deleted.md\0"
        b":000000 120000 0000 2222 A\0link.md\0"
        b":100644 100755 1111 3333 M\0exec.md\0"
    )
    assert checker.parse_diff_raw_z(data) == ["new file.md", "exec.md"]


def test_parse_ls_tree_z() -> None:
    data = (
        b"100644 blob aaa\tpage.md\0"
        b"120000 blob bbb\tlink.md\0"
        b"040000 tree ccc\tdir\0"
        b"160000 commit ddd\tsub\0"
        b"\0"
    )
    assert checker.parse_ls_tree_z(data) == [
        checker.TreeEntry(b"100644", b"aaa", "page.md")
    ]


def test_parse_ls_files_stage_z() -> None:
    data = (
        b"100644 aaa 0\tpage.md\0"
        b"100644 bbb 1\tpage.md\0"
        b"120000 ccc 0\tlink.md\0"
        b"100644 ddd 0\tother file.md\0"
        b"\0"
    )
    assert checker.parse_ls_files_stage_z(data) == ["page.md", "other file.md"]


def test_read_blobs_empty_and_missing(tmp_path: Path) -> None:
    repo = _init_repo(tmp_path)
    assert checker.read_blobs(repo, []) == {}
    oid = _git(repo, "rev-parse", "HEAD:a.md").encode("ascii")
    assert checker.read_blobs(repo, [oid, oid]) == {oid: b"alpha\n"}
    with pytest.raises(RuntimeError, match="unexpected header"):
        checker.read_blobs(repo, [b"0" * 40])


def test_parse_package_validation() -> None:
    assert checker._parse_package("dest=src") == ("dest", "src")  # noqa: SLF001
    for bad in ("no-equals", "=src", "dest="):
        with pytest.raises(argparse.ArgumentTypeError, match="expected DEST=SRC"):
            checker._parse_package(bad)  # noqa: SLF001


def test_from_ref_without_to_ref_fails(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    monkeypatch.setenv("PRE_COMMIT_FROM_REF", "HEAD~1")
    monkeypatch.delenv("PRE_COMMIT_TO_REF", raising=False)
    assert checker.run_vale(_make_args(runfiles), repo, repo) == 2
    assert "without PRE_COMMIT_TO_REF" in capsys.readouterr().err


def test_push_reads_commit_and_filters_baseline(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capfd: pytest.CaptureFixture[str],
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    base = _git(repo, "rev-parse", "HEAD")

    _write(repo, "a.md", "updated\n")
    _write(repo, "renamed.md", "moved\n")
    (repo / "b.md").unlink()
    _write(repo, "docs/src/requirements/r.yaml", "shall: ok\n")
    _write(repo, ".vale/alerts.txt", "# h\n2 a.md\n5 b.md\n1 renamed.md\n")
    _write(repo, "tmp/ignored.md", "ignored\n")
    head = _commit(repo, "change")

    # Mutate working tree and stage deletion afterwards: commit contents win.
    _write(repo, "a.md", "worktree edit\n")
    (repo / "renamed.md").unlink()
    _git(repo, "rm", "-q", "renamed.md")

    monkeypatch.setenv("PRE_COMMIT_FROM_REF", base)
    monkeypatch.setenv("PRE_COMMIT_TO_REF", head)
    monkeypatch.setenv("STUB_EXIT", "7")

    args = _make_args(runfiles)
    assert checker.run_vale(args, repo, repo) == 7
    out = capfd.readouterr().out
    lines = dict(line.split("=", 1) for line in out.splitlines() if "=" in line)
    files = {line[5:] for line in out.splitlines() if line.startswith("FILE=")}
    baseline_lines = [
        line[9:] for line in out.splitlines() if line.startswith("BASELINE=")
    ]

    scratch = Path(lines["PWD"]).parent
    assert not scratch.exists()
    assert Path(lines["TEST_TMPDIR"]).parent == scratch
    assert Path(lines["XDG_CACHE_HOME"]).parent == scratch
    assert files == {
        "./.vale.ini",
        "./.vale/alerts.txt",
        "./.vale/project/Rule.yml",
        "./a.md",
        "./docs/src/requirements/r.yaml",
        "./renamed.md",
    }
    assert baseline_lines == ["2 a.md", "1 renamed.md"]
    assert "--allow-empty" in lines["ARGS"]
    assert "--baseline .vale/alerts.txt" in lines["ARGS"]


@pytest.mark.parametrize("from_ref", ["", ZERO_SHA])
def test_push_without_from_ref_checks_all_tracked_files(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capfd: pytest.CaptureFixture[str],
    from_ref: str,
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    head = _git(repo, "rev-parse", "HEAD")
    monkeypatch.setenv("PRE_COMMIT_FROM_REF", from_ref)
    monkeypatch.setenv("PRE_COMMIT_TO_REF", head)
    assert checker.run_vale(_make_args(runfiles), repo, repo) == 0
    files = {
        line[5:]
        for line in capfd.readouterr().out.splitlines()
        if line.startswith("FILE=")
    }
    assert "./a.md" in files
    assert "./b.md" in files


def test_push_without_baseline_file_or_option(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capfd: pytest.CaptureFixture[str],
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    base = _git(repo, "rev-parse", "HEAD")
    (repo / ".vale/alerts.txt").unlink()
    _write(repo, "a.md", "changed\n")
    head = _commit(repo, "drop baseline")

    monkeypatch.setenv("PRE_COMMIT_FROM_REF", base)
    monkeypatch.setenv("PRE_COMMIT_TO_REF", head)

    assert checker.run_vale(_make_args(runfiles), repo, repo) == 0
    out = capfd.readouterr().out
    assert not any(line.startswith("BASELINE=") for line in out.splitlines())

    assert checker.run_vale(_make_args(runfiles, baseline=""), repo, repo) == 0
    out = capfd.readouterr().out
    assert "--baseline" not in out


def test_manual_mode_reads_tracked_worktree_and_normalizes_paths(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capfd: pytest.CaptureFixture[str],
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    docs = repo / "docs"
    docs.mkdir()
    _write(repo, "docs/page.md", "initial\n")
    _write(repo, "docs/deleted.md", "gone\n")
    _commit(repo, "docs")
    _write(repo, "docs/page.md", "working tree edit\n")
    (repo / "docs/deleted.md").unlink()
    _write(repo, "docs/untracked.md", "untracked\n")

    monkeypatch.delenv("PRE_COMMIT_FROM_REF", raising=False)
    monkeypatch.delenv("PRE_COMMIT_TO_REF", raising=False)

    args = _make_args(runfiles, ["page.md", "deleted.md", "untracked.md"])
    assert checker.run_vale(args, repo, docs) == 0
    out = capfd.readouterr().out
    files = {line[5:] for line in out.splitlines() if line.startswith("FILE=")}
    assert files == {
        "./.vale.ini",
        "./.vale/alerts.txt",
        "./.vale/project/Rule.yml",
        "./docs/page.md",
    }

    assert checker.run_vale(_make_args(runfiles, []), repo, repo) == 0
    out = capfd.readouterr().out
    assert "./docs/page.md" not in out

    outside = tmp_path / "outside.md"
    outside.write_text("outside\n", encoding="utf-8")
    with pytest.raises(checker.GitError):
        checker.run_vale(_make_args(runfiles, [str(outside)]), repo, docs)


def test_manual_mode_without_baseline(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capfd: pytest.CaptureFixture[str],
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    monkeypatch.delenv("PRE_COMMIT_FROM_REF", raising=False)
    monkeypatch.delenv("PRE_COMMIT_TO_REF", raising=False)
    assert (
        checker.run_vale(_make_args(runfiles, ["a.md"], baseline=""), repo, repo) == 0
    )
    assert "--baseline" not in capfd.readouterr().out


def test_main_reports_git_error(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    runfiles = _make_runfiles(tmp_path)
    repo = _init_repo(tmp_path)
    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(repo))
    monkeypatch.setenv("BUILD_WORKING_DIRECTORY", str(repo))
    monkeypatch.setenv("PRE_COMMIT_FROM_REF", "missing-ref")
    monkeypatch.setenv("PRE_COMMIT_TO_REF", "HEAD")
    argv = [
        "check_vale_files.py",
        "--runfiles",
        str(runfiles),
        "--vale-sh",
        "vale.sh",
        "--config",
        ".vale.ini",
        "--words",
        "words.txt",
        "--accept",
        "accept.txt",
    ]
    monkeypatch.setattr(sys, "argv", argv)
    assert checker.main() == 1
    assert "vale_files: FAIL:" in capsys.readouterr().err
