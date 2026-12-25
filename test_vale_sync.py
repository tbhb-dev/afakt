# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Keep files installed by //:vale_sync out of Git and repository checks."""

import ast
import subprocess
from itertools import batched
from pathlib import Path, PurePosixPath


def test_synced_files_are_excluded() -> None:
    """Exclude every synced file and keep the first-party rules."""
    # The target installs the packages before pytest starts, into a copy of its files.
    assert any(Path(".vale/config/scripts").iterdir())
    assert any(Path(".vale/config/templates").iterdir())
    metadata = Path(".vale/.vale-config/sync")
    metadata.mkdir(parents=True, exist_ok=True)
    (metadata / ".gitignore").touch()
    (metadata / "stamp").touch()
    generated = {path.as_posix() for path in Path(".vale").rglob("*") if path.is_file()}
    first_party = ".vale/afakt/Semicolons.yml"
    paths = generated | {first_party}

    subprocess.run(["git", "init", "--quiet"], check=True)
    ignored = subprocess.run(
        ["git", "check-ignore", "-v", "-z", "--stdin"],
        input="\0".join(sorted(paths)) + "\0",
        check=False,
        capture_output=True,
        encoding="utf-8",
    )
    assert ignored.returncode in (0, 1), ignored.stderr
    fields = ignored.stdout.split("\0")[:-1]
    sources = {path: source for source, _, _, path in batched(fields, 4, strict=True)}
    assert first_party not in sources
    assert sources.keys() == generated, (
        sorted(generated - sources.keys()),
        sorted(sources.keys() - generated),
    )
    assert not (
        nested := {
            path: source for path, source in sources.items() if source != ".gitignore"
        }
    ), nested

    untracked = subprocess.run(
        ["git", "ls-files", "--others", "--exclude-standard", ".vale"],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    assert not untracked, untracked

    build = ast.parse(Path("BUILD.bazel").read_text(encoding="utf-8"))
    (repo_files,) = [
        statement.value
        for statement in build.body
        if isinstance(statement, ast.Expr)
        and isinstance(statement.value, ast.Call)
        and isinstance(statement.value.func, ast.Name)
        and statement.value.func.id == "repo_files"
    ]
    (exclude,) = [
        keyword.value for keyword in repo_files.keywords if keyword.arg == "exclude"
    ]
    patterns = ast.literal_eval(exclude)
    assert isinstance(patterns, list)
    assert all(isinstance(pattern, str) for pattern in patterns)
    excluded = {
        path
        for path in paths
        if any(
            PurePosixPath(path).full_match(pattern, case_sensitive=True)
            for pattern in patterns
        )
    }
    assert first_party not in excluded
    assert not (unmatched := generated - excluded), sorted(unmatched)
