# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Show that an old afakt's image stays, without registry access."""

import json
import os
import runpy
import shutil
import subprocess
import sys
from datetime import UTC, datetime, timedelta
from pathlib import Path
from typing import TYPE_CHECKING

import prune_bases
import pytest
from prune_bases import expired, pinned

if TYPE_CHECKING:
    from collections.abc import Iterator

NOW = datetime(2026, 12, 24, tzinfo=UTC)
PATH = "/orgs/tbhb-dev/packages/container/afakt-vm-base-arm64/versions"
OUTBOUND = "internal/adapter/outbound"
SHALLOW = ("git", "rev-parse", "--is-shallow-repository")
FETCH = ("git", "fetch", "--quiet", "origin", "main")
LOG = (
    *("git", "log", "--first-parent", "--format=", "--patch", "FETCH_HEAD"),
    *("--", ":(glob)**/images.txt"),
)
LIST = ("gh", "api", "--paginate", "--slurp", f"{PATH}?per_page=100")


def digest(count: int) -> str:
    return f"sha256:{count:064x}"


def version(
    count: int, days: float, tags: list[str] | None = None, now: datetime = NOW
) -> dict:
    if tags is None:
        tags = [f"v0.1.0-dev.{count}_abcdef0"]
    return {
        "id": count,
        "name": digest(count),
        "updated_at": f"{now - timedelta(days=days):%Y-%m-%dT%H:%M:%SZ}",
        "metadata": {"container": {"tags": tags}},
    }


class Commands:
    """Answers for git and gh, and records each call."""

    def __init__(self) -> None:
        now = datetime.now(UTC)
        pages = [[version(1, 31, now=now), version(2, 31, now=now)]]
        pages += [[version(3, 29, now=now), version(4, 31, now=now)]]
        self.calls: list[tuple[str, ...]] = []
        self.answers = {
            SHALLOW: "false\n",
            FETCH: "",
            LOG: f"-ghcr.io/tbhb-dev/afakt-vm-base-arm64@{digest(2)}\n",
            LIST: json.dumps(pages),
        }

    def __call__(self, *args: str) -> str:
        self.calls.append(args)
        if "DELETE" in args:
            return ""
        if args not in self.answers:
            raise subprocess.CalledProcessError(1, args)
        return self.answers[args]


@pytest.fixture
def commands() -> Iterator[Commands]:
    fake = Commands()
    real_output, real_argv = prune_bases.output, sys.argv
    prune_bases.output, sys.argv = fake, ["prune_bases.py", "vm-base-arm64"]
    yield fake
    prune_bases.output, sys.argv = real_output, real_argv


def test_only_age_expires_an_image() -> None:
    young = [version(count, 29.9) for count in range(1, 200)]
    assert not expired(young, set(), NOW)
    assert expired([*young, version(200, 30.1)], set(), NOW) == [200]


@pytest.mark.parametrize(
    "tags",
    [
        ["v0.1.0-dev.1_abcdef0", "latest"],
        ["v0.1.0-dev.1_abcdef0", "stable"],
        ["sha256-" + "0" * 64],
        [],
    ],
)
def test_other_tags_keep_an_old_image(tags: list[str]) -> None:
    assert not expired([version(1, 400, tags)], set(), NOW)


def test_a_pin_keeps_an_old_image() -> None:
    versions = [version(1, 400), version(2, 400)]
    assert expired(versions, {digest(1)}, NOW) == [2]


def git(repo: Path, *args: str) -> None:
    subprocess.run(["git", "-C", repo, *args], check=True)


def pin(repo: Path, count: int, path: str = "images.txt") -> None:
    file = repo / path
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(f"ghcr.io/tbhb-dev/afakt-vm-base-arm64@{digest(count)}\n")
    commit(repo)


def commit(repo: Path) -> None:
    git(repo, "add", "--all")
    git(repo, "commit", "--quiet", "--message=change")


@pytest.fixture
def main(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    """Return a repository that stands in for GitHub's."""
    config = tmp_path / "gitconfig"
    config.write_text("[user]\nname = test\nemail = test@example.org\n")
    monkeypatch.setenv("GIT_CONFIG_GLOBAL", str(config))
    repo = tmp_path / "main"
    subprocess.run(
        ["git", "init", "--quiet", "--initial-branch=main", repo], check=True
    )
    return repo


def checkout(main: Path, monkeypatch: pytest.MonkeyPatch, *args: str) -> None:
    clone = main.with_name("clone")
    url = main.as_uri()
    subprocess.run(["git", "clone", "--quiet", *args, url, clone], check=True)
    monkeypatch.chdir(clone)


def test_every_pin_of_main_counts(main: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    pin(main, 1)
    pin(main, 2)  # Removes the first one.
    git(main, "switch", "--quiet", "--create", "change")
    pin(main, 3, "merged/images.txt")
    git(main, "switch", "--quiet", "main")
    git(main, "merge", "--quiet", "--no-ff", "--message=merge", "change")
    (main / "moved").mkdir()
    git(main, "mv", "images.txt", "moved/images.txt")
    commit(main)
    pin(main, 9, "other.txt")
    checkout(main, monkeypatch)
    pin(main, 4, "moved/images.txt")  # The clone gets it only from the fetch.
    assert pinned() == {digest(count) for count in (1, 2, 3, 4)}


def test_a_shallow_clone_is_refused(
    main: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    pin(main, 1)
    pin(main, 2)
    checkout(main, monkeypatch, "--depth=1")
    with pytest.raises(SystemExit, match="incomplete"):
        pinned()


@pytest.mark.parametrize(
    ("folder", "count"), [("vmimage", 2), ("cloudhypervisor/boottest", 1)]
)
def test_each_pin_file_counts(
    main: Path, monkeypatch: pytest.MonkeyPatch, folder: str, count: int
) -> None:
    # Under another name, the file's images would expire.
    source = Path(prune_bases.__file__).parents[2] / OUTBOUND / folder
    shutil.copytree(source, main / OUTBOUND / folder)
    commit(main)
    checkout(main, monkeypatch)
    assert len(pinned()) == count


def test_main_deletes_only_stale_images(commands: Commands) -> None:
    prune_bases.main()
    deleted = [("gh", "api", "-X", "DELETE", f"{PATH}/{i}") for i in (1, 4)]
    assert commands.calls == [SHALLOW, FETCH, LOG, LIST, *deleted]


@pytest.mark.parametrize(
    ("command", "answer"),
    [(SHALLOW, "true\n"), (LOG, ""), (SHALLOW, None), (FETCH, None), (LOG, None)],
)
def test_unclear_pins_delete_nothing(
    commands: Commands, command: tuple[str, ...], answer: str | None
) -> None:
    if answer is None:
        del commands.answers[command]
    else:
        commands.answers[command] = answer
    with pytest.raises((SystemExit, subprocess.CalledProcessError)):
        prune_bases.main()
    assert commands.calls[-1] == command


def test_the_script_runs_main(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    git_answer = f"case $1 in rev-parse) echo false ;; log) echo {digest(1)} ;; esac"
    for name, answer in (("gh", "echo '[]'"), ("git", git_answer)):
        tool = tmp_path / name
        tool.write_text(f"#!/bin/sh\n{answer}\n")
        tool.chmod(0o755)
    monkeypatch.setenv("PATH", f"{tmp_path}{os.pathsep}{os.environ['PATH']}")
    real_argv, sys.argv = sys.argv, ["prune_bases.py", "base-alpine"]
    try:
        runpy.run_path(prune_bases.__file__, run_name="__main__")
    finally:
        sys.argv = real_argv
