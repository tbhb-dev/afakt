# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard what pruning deletes, against recorded answers of GitHub."""

import json
import runpy
import subprocess
import sys
from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest

sys.path.insert(0, str(Path("ci/release").resolve()))

import prune  # noqa: F401  # coverage measures the module by this name

BASE = "/orgs/tbhb-dev/packages/container"
OTHERS = ("afakt", "afakt-workload", "afakt-guest-init")
PACKAGES = (*OTHERS, "afakt-server", "afakt-bundle")
TAGS = "repos/tbhb-dev/afakt/git/refs/tags"


def release(count: int) -> str:
    return f"v0.1.0-dev.{count}_abcdef0"


def git_refs(counts: range | list[int]) -> list[dict]:
    refs = [{"ref": f"refs/tags/{release(c).replace('_', '+')}"} for c in counts]
    return [*refs, {"ref": "refs/tags/v0.1.0"}]


def stamp(days: float) -> str:
    created = datetime.now(UTC) - timedelta(days=days)
    return created.strftime("%Y-%m-%dT%H:%M:%SZ")


def version(count: int, days: float, *extra: str, updated: float | None = None) -> dict:
    return {
        "id": count,
        "created_at": stamp(days),
        "updated_at": stamp(days if updated is None else updated),
        "metadata": {"container": {"tags": [release(count), *extra]}},
    }


def run(
    monkeypatch: pytest.MonkeyPatch,
    refs: list[dict] | None,
    packages: dict[str, list[dict]],
    *args: str,
    deleted: list[str] | None = None,
) -> list[str]:
    """Run the script and return the paths that it asked GitHub to delete."""
    deleted = [] if deleted is None else deleted

    def github(command: tuple[str, ...], **_: object) -> str:
        if "DELETE" in command:
            deleted.append(command[-1])
            return ""
        path = command[-1]
        if path == "repos/tbhb-dev/afakt/git/matching-refs/tags/v":
            if refs is None:
                raise subprocess.CalledProcessError(1, command)
            return json.dumps([refs])
        return json.dumps([packages.get(path.split("/")[-2], [])])

    monkeypatch.setattr(subprocess, "check_output", github)
    monkeypatch.setattr(sys, "argv", ["prune.py", *args])
    runpy.run_path("ci/release/prune.py", run_name="__main__")
    return deleted


@pytest.mark.parametrize("releases", [10, 15])
def test_bundles_and_their_tags_stay_for_14_days(
    releases: int, monkeypatch: pytest.MonkeyPatch
) -> None:
    # Release 1 is expired, 2 has another tag, 3 has no bundle, and 15 is old
    # but one of the newest ten.
    bundles = [version(1, 15), version(2, 15, "keep"), version(15, 30)]
    bundles += [version(count, 13) for count in range(4, 15)]
    other = [version(count, 2) for count in range(1, releases + 1)]
    packages = dict.fromkeys(OTHERS, other) | {"afakt-bundle": bundles[:]}
    if releases == 10:
        packages["afakt-bundle"] = [version(count, 30) for count in range(1, 11)]
    deleted = run(monkeypatch, git_refs(range(1, releases + 1)), packages)
    old = [1, 2, 3, 4, 5] if releases > 10 else []
    # The other packages still keep ten versions, whatever their age.
    expected = [f"{BASE}/{name}/versions/{count}" for name in OTHERS for count in old]
    if old:
        expected.append(f"{BASE}/afakt-bundle/versions/1")
        expected += [f"{TAGS}/v0.1.0-dev.{count}+abcdef0" for count in (3, 1)]
    assert deleted == expected


def test_server_images_and_their_tags_stay_for_30_days(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    # Release 1 is expired, 2 has only its server's image left, and 15 is old but
    # one of the newest ten. The bundles of 1 and 2 went long ago.
    servers = [version(1, 31), version(2, 29), version(15, 40)]
    bundles = [version(count, 13) for count in range(3, 16)]
    packages = {"afakt-server": servers, "afakt-bundle": bundles}
    assert run(monkeypatch, git_refs(range(1, 16)), packages) == [
        f"{BASE}/afakt-server/versions/1",
        f"{TAGS}/v0.1.0-dev.1+abcdef0",
    ]


@pytest.mark.parametrize("package", PACKAGES)
def test_canceled_releases_go_after_a_day(
    package: str, monkeypatch: pytest.MonkeyPatch
) -> None:
    # Releases 20 and up have no Git tag. 22 may still be running, 23 is being
    # run again, 24 has another tag, and 25 shares its version with a release
    # that has a Git tag.
    found = [
        version(20, 1.1),
        version(21, 30),
        version(22, 0.9),
        version(23, 30, updated=0.1),
        version(24, 30, "latest"),
        version(25, 30, release(10)),
        {**version(26, 30), "metadata": {"container": {"tags": []}}},
    ]
    deleted = run(monkeypatch, git_refs(range(1, 11)), {package: found})
    assert deleted == [f"{BASE}/{package}/versions/{count}" for count in (20, 21)]


def test_an_expired_release_shared_with_a_canceled_one_waits(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    shared = version(1, 30, release(20), updated=0.1)
    packages = {"afakt-guest-init": [shared], "afakt-bundle": [version(1, 13)]}
    packages["afakt-bundle"][0]["metadata"]["container"]["tags"].append(release(20))
    assert not run(monkeypatch, git_refs(range(1, 12)), packages)


@pytest.mark.parametrize(
    ("refs", "error"),
    [
        (None, subprocess.CalledProcessError),
        ([], SystemExit),
        ([{"ref": "refs/tags/v0.1.0"}], SystemExit),
    ],
)
def test_nothing_goes_without_the_git_tags(
    refs: list[dict] | None,
    error: type[BaseException],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    deleted: list[str] = []
    packages = {name: [version(20, 30)] for name in PACKAGES}
    with pytest.raises(error):
        run(monkeypatch, refs, packages, deleted=deleted)
    assert not deleted


def test_a_dry_run_only_prints(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    packages = {"afakt": [version(20, 30)]}
    assert not run(monkeypatch, git_refs(range(1, 12)), packages, "--dry-run")
    assert capsys.readouterr().out.splitlines() == [
        f"would delete {BASE}/afakt/versions/20 {release(20)}",
        f"would delete {TAGS}/v0.1.0-dev.1+abcdef0 v0.1.0-dev.1+abcdef0",
    ]
