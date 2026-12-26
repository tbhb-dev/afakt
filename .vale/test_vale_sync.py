# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard against commits and checks seeing files that //:vale_sync installs."""

import ast
import subprocess
from pathlib import Path, PurePosixPath

FIRST_PARTY_RULE = ".vale/afakt/Semicolons.yml"
# First-party files that the copy of the tree has beside the packages.
OWN_FILES = {".vale/BUILD.bazel", ".vale/test_vale_sync.py"}
SYNC_METADATA = (
    ".vale/.vale-config/sync/.gitignore",
    ".vale/.vale-config/sync/stamp",
)


def _repo_files_excludes(build_file: Path) -> list[str]:
    source = build_file.read_text(encoding="utf-8")
    tree = ast.parse(source, filename=str(build_file))
    calls = [
        stmt.value
        for stmt in tree.body
        if isinstance(stmt, ast.Expr)
        and isinstance(stmt.value, ast.Call)
        and isinstance(stmt.value.func, ast.Name)
        and stmt.value.func.id == "repo_files"
    ]
    assert len(calls) == 1, f"expected one top-level repo_files call, got {len(calls)}"
    keywords = [kw.value for kw in calls[0].keywords if kw.arg == "exclude"]
    assert len(keywords) == 1, f"expected one exclude argument, got {len(keywords)}"
    excludes = ast.literal_eval(keywords[0])
    assert isinstance(excludes, list), (
        f"exclude must be a list, got {type(excludes).__name__}"
    )
    assert all(isinstance(item, str) for item in excludes), (
        "exclude entries must be strings"
    )
    return excludes


def _matches_any(path: str, patterns: list[str]) -> bool:
    posix = PurePosixPath(path)
    return any(posix.full_match(pattern, case_sensitive=True) for pattern in patterns)


def _git_check_ignore(paths: list[str]) -> dict[str, str]:
    result = subprocess.run(
        ["git", "check-ignore", "-v", "-z", "--stdin"],
        input="\0".join(paths) + "\0",
        check=True,
        capture_output=True,
        text=True,
    )
    fields = result.stdout.split("\0")
    assert fields[-1] == "", f"unexpected trailing output: {fields[-1]!r}"
    fields = fields[:-1]
    assert len(fields) % 4 == 0, f"malformed check-ignore records: {fields!r}"
    return {fields[i + 3]: fields[i] for i in range(0, len(fields), 4)}


def test_git_ignores_and_repo_files_exclude_synced_files() -> None:
    """After a sync, git ignores and repo_files excludes every generated file."""
    # The target installs the packages before pytest starts, into a copy of its files.
    assert any(Path(".vale/config/scripts").iterdir())
    assert any(Path(".vale/config/templates").iterdir())

    for rel_path in SYNC_METADATA:
        path = Path(rel_path)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.touch()

    synced_files = sorted(
        path.as_posix()
        for path in Path(".vale").rglob("*")
        if path.is_file() and path.as_posix() not in OWN_FILES
    )
    synced_set = set(synced_files)
    checked_paths = [*synced_files, FIRST_PARTY_RULE]

    subprocess.run(["git", "init", "--quiet"], check=True)
    ignored = _git_check_ignore(checked_paths)
    assert FIRST_PARTY_RULE not in ignored, (
        f"root .gitignore must not ignore {FIRST_PARTY_RULE}"
    )
    assert synced_set <= ignored.keys(), (
        f"not ignored by git: {sorted(synced_set - ignored.keys())}"
    )
    assert ignored == dict.fromkeys(synced_files, ".gitignore"), (
        f"expected root .gitignore matches, got sources {sorted(set(ignored.values()))}"
    )

    untracked = subprocess.run(
        ["git", "ls-files", "--others", "--exclude-standard", ".vale"],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    assert set(untracked.split()) == OWN_FILES

    excludes = [
        f".vale/{pattern}"
        for pattern in _repo_files_excludes(Path(".vale/BUILD.bazel"))
    ]
    excluded = {path for path in checked_paths if _matches_any(path, excludes)}
    assert FIRST_PARTY_RULE not in excluded, (
        f"repo_files must not exclude {FIRST_PARTY_RULE}"
    )
    assert synced_set <= excluded, (
        f"not excluded by repo_files: {sorted(synced_set - excluded)}"
    )
