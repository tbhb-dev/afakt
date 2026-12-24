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
INCLUDES = ("*.md", "docs/src/requirements/*.yaml")
STUB = (
    "#!/usr/bin/env bash\nset -euo pipefail\n"
    'printf "PWD=%s\\nARGS=%s\\n" "$PWD" "$*"\n'
    'printf "TMP=%s\\nCACHE=%s\\n" "$TEST_TMPDIR" "$XDG_CACHE_HOME"\n'
    'find . -type f | LC_ALL=C sort | sed "s/^/FILE=/"\n'
    '[[ -f .vale/alerts.txt ]] && sed "s/^/BASE=/" .vale/alerts.txt\n'
    'exit "${STUB_EXIT:-0}"\n'
)


def _git(repo: Path, *args: str) -> str:
    return subprocess.run(
        ["git", *args],
        cwd=repo,
        env=GIT_ENV,
        check=True,
        capture_output=True,
        text=True,
    ).stdout.strip()


def _write(root: Path, rel: str, text: str) -> Path:
    path = root / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


def _commit(repo: Path, msg: str) -> str:
    _git(repo, "add", "-A")
    _git(repo, "commit", "-q", "-m", msg)
    return _git(repo, "rev-parse", "HEAD")


def _setup(tmp_path: Path) -> tuple[Path, Path]:
    runfiles, repo = tmp_path / "runfiles", tmp_path / "repo"
    _write(runfiles, "words.txt", "workerd\n")
    _write(runfiles, "accept.txt", "afakt\n")
    _write(runfiles, "pkg/Google.zip", "zip")
    _write(runfiles, "vale.sh", STUB).chmod(0o755)
    repo.mkdir()
    _git(repo, "init", "-q", "-b", "main")
    _write(repo, ".vale.ini", "StylesPath = .vale\n")
    _write(repo, ".vale/project/Rule.yml", "extends: existence\n")
    _write(repo, ".vale/Google/Skip.yml", "skip\n")
    _write(repo, ".vale/alerts.txt", "# h\n2 a.md\n5 b.md\n")
    _write(repo, "a.md", "alpha\n")
    _write(repo, "b.md", "beta\n")
    _commit(repo, "init")
    return runfiles, repo


def _args(
    runfiles: Path, files: list[str] | None = None, base: str = ".vale/alerts.txt"
) -> argparse.Namespace:
    return checker.parse_args(
        [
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
            "--package",
            "vale/packages/000/Google.zip=pkg/Google.zip",
            *(("--baseline", base) if base else ()),
            *(x for p in INCLUDES for x in ("--include", p)),
            *(("--", *files) if files else ()),
        ]
    )


def test_select_filter_zero_and_package() -> None:
    assert checker.is_zero_ref("0" * 40)
    assert not checker.is_zero_ref("")
    assert not checker.is_zero_ref("HEAD")
    picked = checker.select_pages(
        ["a.md", "a.md", ".vale/Google/x.md", "x.yaml", "docs/src/requirements/r.yaml"],
        INCLUDES,
    )
    assert picked == ["a.md", "docs/src/requirements/r.yaml"]
    assert (
        checker.filter_baseline("# c\n\nbad\n2 a.md\r\n4 b.md\n1 a.md\n", {"a.md"})
        == "2 a.md\n1 a.md\n"
    )
    assert checker._parse_package("d=s") == ("d", "s")  # noqa: SLF001
    for bad in ("no-eq", "=s", "d="):
        with pytest.raises(argparse.ArgumentTypeError, match="expected DEST=SRC"):
            checker._parse_package(bad)  # noqa: SLF001


def test_push_modes_and_isolation(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capfd: pytest.CaptureFixture[str]
) -> None:
    runfiles, repo = _setup(tmp_path)
    base = _git(repo, "rev-parse", "HEAD")
    _write(repo, "a.md", "new\n")
    _write(repo, "mv.md", "mv\n")
    (repo / "b.md").unlink()
    _write(repo, "docs/src/requirements/r.yaml", "shall: ok\n")
    _write(repo, ".vale/alerts.txt", "# h\n2 a.md\n5 b.md\n1 mv.md\n")
    (repo / "sym.md").symlink_to("a.md")
    head = _commit(repo, "chg")
    _write(repo, "a.md", "wt\n")
    (repo / "mv.md").unlink()
    _git(repo, "rm", "-q", "mv.md")

    monkeypatch.setenv("PRE_COMMIT_FROM_REF", base)
    monkeypatch.setenv("PRE_COMMIT_TO_REF", head)
    monkeypatch.setenv("STUB_EXIT", "7")
    assert checker.run_vale(_args(runfiles), repo, repo) == 7
    out = capfd.readouterr().out.splitlines()
    kv = dict(x.split("=", 1) for x in out if "=" in x)
    scratch = Path(kv["PWD"]).parent
    assert not scratch.exists()
    assert Path(kv["TMP"]).parent == scratch
    assert Path(kv["CACHE"]).parent == scratch
    want = {
        "./.vale.ini", "./.vale/alerts.txt", "./.vale/project/Rule.yml",
        "./a.md", "./docs/src/requirements/r.yaml", "./mv.md",
    }  # fmt: skip
    assert {x[5:] for x in out if x.startswith("FILE=")} == want
    assert [x[5:] for x in out if x.startswith("BASE=")] == ["2 a.md", "1 mv.md"]
    monkeypatch.setenv("PRE_COMMIT_FROM_REF", "0" * 40)
    monkeypatch.setenv("STUB_EXIT", "0")
    assert checker.run_vale(_args(runfiles, base=""), repo, repo) == 0
    assert "--baseline" not in capfd.readouterr().out


def test_manual_errors_and_vale_sh(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capfd: pytest.CaptureFixture[str]
) -> None:
    runfiles, repo = _setup(tmp_path)
    _write(repo, "docs/p.md", "i\n")
    _write(repo, "docs/g.md", "g\n")
    (repo / "docs/s.md").symlink_to("p.md")
    _commit(repo, "docs")
    _write(repo, "docs/p.md", "e\n")
    (repo / "docs/g.md").unlink()
    _write(repo, "docs/u.md", "u\n")
    monkeypatch.delenv("PRE_COMMIT_FROM_REF", raising=False)
    monkeypatch.delenv("PRE_COMMIT_TO_REF", raising=False)
    assert (
        checker.run_vale(
            _args(runfiles, ["p.md", "g.md", "u.md", "s.md"]), repo, repo / "docs"
        )
        == 0
    )
    assert "./docs/p.md" in capfd.readouterr().out
    assert checker.run_vale(_args(runfiles, [], base=""), repo, repo) == 0
    assert "--baseline" not in capfd.readouterr().out

    out_md = _write(tmp_path, "out.md", "x\n")
    with pytest.raises(checker.GitError):
        checker.run_vale(_args(runfiles, [str(out_md)]), repo, repo)
    monkeypatch.setenv("PRE_COMMIT_FROM_REF", "HEAD~1")
    assert checker.run_vale(_args(runfiles), repo, repo) == 2
    assert "without PRE_COMMIT_TO_REF" in capfd.readouterr().err
    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(repo))
    monkeypatch.setenv("PRE_COMMIT_FROM_REF", "missing")
    monkeypatch.setenv("PRE_COMMIT_TO_REF", "HEAD")
    monkeypatch.setattr(
        sys,
        "argv",
        [
            "x",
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
        ],
    )
    assert checker.main() == 1
    assert "vale_files: FAIL:" in capfd.readouterr().err

    empty = tmp_path / "empty"
    empty.mkdir()
    vale_sh = str(Path("lint/private/vale.sh").resolve())
    env = {**os.environ, "TEST_TMPDIR": str(empty), "XDG_CACHE_HOME": str(empty)}
    ok = subprocess.run(
        ["bash", vale_sh, ".vale.ini", "--allow-empty", "--include", "*.md"],
        cwd=empty,
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    assert ok.returncode == 0
    assert "vale: no page to check" in ok.stdout
    bad = subprocess.run(
        ["bash", vale_sh, ".vale.ini", "--include", "*.md"],
        cwd=empty,
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    assert bad.returncode == 1
