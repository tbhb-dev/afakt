# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard what pruning deletes, against recorded answers of GitHub and its registry."""

import json
import re
import runpy
import subprocess
import sys
import time
from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest

sys.path.insert(0, str(Path("ci/release").resolve()))

import prune  # coverage measures the module by this name

BASE = "/orgs/tbhb-dev/packages/container"
OTHERS = ("afakt", "afakt-workload", "afakt-guest-init")
PACKAGES = (*OTHERS, "afakt-server", "afakt-bundle")
TAGS = "repos/tbhb-dev/afakt/git/refs/tags"
GB = 1_000_000_000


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
        "name": f"sha256:{count}",
        "created_at": stamp(days),
        "updated_at": stamp(days if updated is None else updated),
        "metadata": {"container": {"tags": [release(count), *extra]}},
    }


def untagged(count: int, days: float = 2) -> dict:
    return version(count, days) | {"metadata": {"container": {"tags": []}}}


def image(**sizes: int) -> dict:
    return {"layers": [{"digest": d, "size": size} for d, size in sizes.items()]}


def index(*counts: int) -> dict:
    return {"manifests": [{"digest": f"sha256:{count}"} for count in counts]}


def run(
    monkeypatch: pytest.MonkeyPatch,
    refs: list[dict] | None,
    packages: dict[str, list[dict]],
    *args: str,
    deleted: list[str] | None = None,
    manifests: dict[int, dict | str | None] | None = None,
) -> list[str]:
    """Run the script and return the paths that it asked GitHub to delete.

    A manifest of None can't be read. A version of None is one that GitHub
    counts and doesn't list. GitHub fails to delete a version marked "refused".
    """
    deleted = [] if deleted is None else deleted
    refused = [
        f"{BASE}/{name}/versions/{v['id']}"
        for name, found in packages.items()
        for v in found
        if v and "refused" in v
    ]

    def github(command: tuple[str, ...], **_: object) -> str:
        if command[:3] == ("oras", "manifest", "fetch"):
            count = int(command[3].rpartition(":")[2])
            manifest = (manifests or {}).get(count, image())
            if manifest is None:
                raise subprocess.CalledProcessError(1, command)
            return manifest if isinstance(manifest, str) else json.dumps(manifest)
        if "DELETE" in command:
            if command[-1] in refused:
                raise subprocess.CalledProcessError(1, command)
            deleted.append(command[-1])
            return ""
        if command[-1] == ".version_count":
            name = command[2].rpartition("/")[2]
            return str(len(packages.get(name, [])))
        path = command[-1]
        if path == "repos/tbhb-dev/afakt/git/matching-refs/tags/v":
            if refs is None:
                raise subprocess.CalledProcessError(1, command)
            return json.dumps([refs])
        return json.dumps([[v for v in packages.get(path.split("/")[-2], []) if v]])

    monkeypatch.setattr(subprocess, "check_output", github)
    monkeypatch.setattr(sys, "argv", ["prune.py", *args])
    runpy.run_path("ci/release/prune.py", run_name="__main__")
    return deleted


def gone(package: str, *counts: int) -> list[str]:
    return [f"{BASE}/{package}/versions/{count}" for count in counts]


def untag(*counts: int) -> list[str]:
    return [f"{TAGS}/v0.1.0-dev.{count}+abcdef0" for count in counts]


@pytest.mark.parametrize(
    ("releases", "size", "shared", "goes"),
    [
        (20, GB, 0, []),  # Exactly the ceiling.
        (21, GB, 0, [1]),
        (15, 16 * GB // 10, 0, [1, 2, 3]),
        (15, 3 * GB, 0, [1, 2, 3, 4, 5]),  # The newest ten alone are over it.
        (15, GB // 10, 16 * GB, []),  # What releases share counts once.
    ],
)
def test_the_oldest_releases_over_the_ceiling_go(
    releases: int,
    size: int,
    shared: int,
    goes: list[int],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    counts = range(1, releases + 1)
    found = [version(count, 1) for count in counts]
    # Each release is a list of one platform image, as the server's image is.
    manifests = {count: index(100 + count) for count in counts}
    for count in counts:
        blobs = {f"own{count}": size - 1, "shared": shared}
        manifests[100 + count] = image(**blobs) | {
            "config": {"digest": f"config{count}", "size": 1}
        }
    # A leftover that no list names counts toward no ceiling.
    manifests[999] = image(leftover=100 * GB)
    platforms = [*(untagged(100 + c) for c in counts), untagged(999)]
    packages = {"afakt-server": [*found, *platforms]}
    deleted = run(monkeypatch, git_refs(counts), packages, manifests=manifests)
    # The platform images of the releases that go are leftovers in the same run.
    leftovers = [*(100 + count for count in goes), 999]
    assert deleted == gone("afakt-server", *goes, *leftovers) + untag(*reversed(goes))


def test_the_ceiling_takes_no_release_that_the_age_rules_keep_for_good(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    # 1 has another tag, and 20 has no Git tag yet. Both count, so 2 goes.
    found = [version(1, 1, "keep"), version(20, 0.1)]
    found += [version(count, 1) for count in range(2, 13)]
    manifests = {v["id"]: image(**{f"own{v['id']}": 16 * GB // 10}) for v in found}
    packages = {"afakt-bundle": found}
    deleted = run(monkeypatch, git_refs(range(1, 13)), packages, manifests=manifests)
    assert deleted == gone("afakt-bundle", 2) + untag(2)


def test_a_tag_stays_while_the_bundle_or_the_server_image_does(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    packages = {
        "afakt-server": [version(count, 1) for count in (1, 2)],
        "afakt-bundle": [version(count, 1) for count in range(1, 12)],
    }
    manifests = {count: image(**{f"own{count}": 3 * GB}) for count in range(3, 12)}
    manifests[1] = image(a=GB)
    refs = git_refs(range(1, 13))
    deleted = run(monkeypatch, refs, packages, manifests=manifests)
    # The ceiling takes the bundles of 1 and 2, and their server images stay.
    assert deleted == gone("afakt-bundle", 1, 2)


@pytest.mark.parametrize("dry_run", [["--dry-run"], []])
@pytest.mark.parametrize("package", PACKAGES)
def test_only_the_servers_leftovers_go_lists_first(
    package: str,
    dry_run: list[str],
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    # 1 is a kept release with platform image 2. 3 and 4 sign them as subjects,
    # and 5 lists signature 6 under the tag that cosign gives it. 7 is younger
    # than a day and lists 8, and nothing tells what 9 is. 13 lists 10, which
    # lists 11, the oldest, and 12 signs 10. Nothing kept names these four,
    # and 13 also names 2, which stays.
    signature = version(5, 30)
    signature["metadata"]["container"]["tags"] = ["sha256-1"]
    found = [version(1, 2), signature, untagged(7, 0.9), untagged(11, 5)]
    found += [untagged(count) for count in (2, 3, 4, 6, 8, 9, 10, 12, 13)]
    manifests = {
        1: index(2),
        2: image(kept=100),
        3: image(a=1) | {"subject": {"digest": "sha256:1"}},
        4: image(b=1) | {"subject": {"digest": "sha256:2"}},
        5: index(6),
        6: image(c=1),
        7: index(8),
        8: image(d=1),
        9: {"blobs": []},
        10: index(11),
        11: image(kept=100, old=7),
        12: image(e=3) | {"subject": {"digest": "sha256:10"}},
        13: index(10, 2),
    }
    packages = {package: found}
    refs = git_refs(range(1, 11))
    deleted = run(monkeypatch, refs, packages, *dry_run, manifests=manifests)
    out = capsys.readouterr().out
    sweeps = package == "afakt-server"
    order = gone(package, 12, 13, 10, 11) if sweeps else []
    assert deleted == ([] if dry_run else order)
    named = [line.split()[2:6] for line in out.splitlines() if "versions/" in line]
    dates = {v["name"]: v["created_at"] for v in found}
    expected = [
        [path, "leftover", f"sha256:{path.rpartition('/')[2]}", "of"] for path in order
    ]
    assert named == (expected if dry_run else [])
    for path in order if dry_run else []:
        digest = f"sha256:{path.rpartition('/')[2]}"
        assert f"leftover {digest} of {dates[digest]}\n" in out
    counted = f"{package}: 4 leftover versions with 10 bytes\n"
    assert (counted in out) == (sweeps or bool(dry_run))


@pytest.mark.parametrize("dry_run", [["--dry-run"], []])
def test_a_run_takes_100_leftovers_and_the_next_one_the_rest(
    dry_run: list[str],
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    # The limit cuts between list 200, the last to go by age, and its images.
    found = [untagged(count, 3) for count in range(100, 199)]
    found += [untagged(200), untagged(201, 4), untagged(202, 4)]
    manifests = {200: index(201, 202)}
    packages = {"afakt-server": found}
    refs = git_refs(range(1, 11))
    first = run(monkeypatch, refs, packages, *dry_run, manifests=manifests)
    out = capsys.readouterr().out
    assert "afakt-server: this run takes 100 leftovers, and 2 wait\n" in out
    if dry_run:
        assert not first
        assert out.count("would delete ") == 100
        assert re.findall(r"^waits: (\S+) of ", out, re.MULTILINE) == [
            "sha256:201",
            "sha256:202",
        ]
        return
    # 201 and 202 are older than 200, and still go after it.
    assert first == gone("afakt-server", *range(100, 199), 200)
    found[:] = [v for v in found if gone("afakt-server", v["id"])[0] not in first]
    second = run(monkeypatch, refs, packages, manifests=manifests)
    assert second == gone("afakt-server", 201, 202)


@pytest.mark.parametrize(
    ("refused", "goes", "tags"),
    [
        # A release over the age limit. Its platform image 101 stays with it.
        (1, [], []),
        # A leftover list. Its image 301 stays with it.
        (300, [1, 101], [1]),
    ],
)
def test_a_failed_deletion_takes_nothing_that_it_names(
    refused: int,
    goes: list[int],
    tags: list[int],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    servers = [version(1, 31), untagged(101, 4), untagged(300, 3), untagged(301)]
    bundles = [version(count, 1) for count in range(2, 13)]
    manifests = {1: index(101), 300: index(301)}
    next(v for v in servers if v["id"] == refused)["refused"] = True
    packages = {"afakt-server": servers, "afakt-bundle": bundles}
    deleted: list[str] = []
    with pytest.raises(SystemExit, match="afakt-server: "):
        run(
            monkeypatch,
            git_refs(range(1, 13)),
            packages,
            deleted=deleted,
            manifests=manifests,
        )
    assert deleted == gone("afakt-server", *goes) + untag(*tags)


@pytest.mark.parametrize("unread", [101, 300])
def test_an_unreadable_leftover_keeps_the_releases_too(
    unread: int, monkeypatch: pytest.MonkeyPatch
) -> None:
    # Release 1 is over the age limit, and the others' cleanup goes on.
    servers = [version(1, 31), untagged(101), untagged(300)]
    bundles = [version(1, 15), *(version(count, 1) for count in range(2, 13))]
    manifests = {1: index(101), unread: None}
    packages = {"afakt-server": servers, "afakt-bundle": bundles}
    deleted: list[str] = []
    with pytest.raises(SystemExit, match="afakt-server: "):
        run(
            monkeypatch,
            git_refs(range(1, 13)),
            packages,
            deleted=deleted,
            manifests=manifests,
        )
    assert deleted == gone("afakt-bundle", 1)


def test_a_dry_run_shows_what_the_ceiling_takes_and_leaves_behind(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    # Release 1 is over the ceiling. Once it's gone, no list names image 101.
    counts = range(1, 12)
    found = [version(count, 1) for count in counts]
    found += [untagged(100 + count) for count in counts]
    manifests = {count: index(100 + count) for count in counts}
    for count in counts:
        manifests[100 + count] = image(**{f"own{count}": 2 * GB})
    packages = {"afakt-server": found}
    refs = git_refs(counts)
    assert not run(monkeypatch, refs, packages, "--dry-run", manifests=manifests)
    lines = capsys.readouterr().out.splitlines()
    for expected in (
        f"afakt-server: the ceiling takes 1, the newest {release(1)} of ",
        f"afakt-server: the oldest release that stays is {release(2)} of ",
        "afakt-server: 1 leftover versions with 2000000000 bytes",
    ):
        assert any(line.startswith(expected) for line in lines), expected


@pytest.mark.parametrize(
    ("answer", "misses", "pauses"),
    [
        ("not found", 1, [2]),
        ("not found", 6, [2, 4, 8, 16, 32]),
        ("unauthorized", 1, []),  # Only "not found" gets another try.
    ],
)
def test_a_manifest_that_is_not_found_is_read_again(
    answer: str, misses: int, pauses: list[int], monkeypatch: pytest.MonkeyPatch
) -> None:
    waited: list[float] = []
    reads: list[str] = []

    def oras(command: tuple[str, ...], **_: object) -> str:
        reads.append(command[-1])
        if len(reads) <= misses:
            stderr = f"{command[-1]}: {answer}"
            raise subprocess.CalledProcessError(1, command, stderr=stderr)
        return "{}"

    monkeypatch.setattr(subprocess, "check_output", oras)
    monkeypatch.setattr(time, "sleep", waited.append)
    if len(pauses) < misses:
        with pytest.raises(subprocess.CalledProcessError):
            prune.read_manifests("afakt", ["sha256:1"])
    else:
        assert prune.read_manifests("afakt", ["sha256:1"]) == {"sha256:1": {}}
    assert waited == pauses
    assert len(reads) == len(pauses) + 1


@pytest.mark.parametrize(
    ("manifest", "unlisted"), [(None, []), ("half an ans", []), (image(), [None])]
)
def test_a_package_that_cannot_be_read_loses_nothing(
    manifest: dict | str | None, unlisted: list, monkeypatch: pytest.MonkeyPatch
) -> None:
    # Release 1 of the server is over the age limit, and 2 is over the ceiling.
    # Release 0 has a Git tag, and no listed version.
    found = [version(1, 31), *(version(count, 1) for count in range(2, 13))]
    bundles = [version(count, 1) for count in range(2, 12)]
    manifests = {count: image(**{f"own{count}": 3 * GB}) for count in range(2, 13)}
    manifests[12] = manifest
    packages = {"afakt-server": [*found, *unlisted], "afakt-bundle": bundles}
    deleted: list[str] = []
    with pytest.raises(SystemExit, match="afakt-server: "):
        run(
            monkeypatch,
            git_refs(range(13)),
            packages,
            deleted=deleted,
            manifests=manifests,
        )
    # The other packages go on. A short list may hide any release, so it keeps
    # every tag.
    assert deleted == gone("afakt-bundle", 2) + ([] if unlisted else untag(0))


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
    # 26 has no tag. It goes from the server's package alone, as a leftover.
    expected = (20, 21, 26) if package == "afakt-server" else (20, 21)
    assert deleted == gone(package, *expected)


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
    lines = capsys.readouterr().out.splitlines()
    assert [line for line in lines if line.startswith("would ")] == [
        f"would delete {BASE}/afakt/versions/20 {release(20)}",
        f"would delete {TAGS}/v0.1.0-dev.1+abcdef0 v0.1.0-dev.1+abcdef0",
    ]
