# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Show which images and signatures go, without registry access."""

import json
import os
import re
import runpy
import shutil
import subprocess
import sys
from datetime import UTC, datetime, timedelta
from itertools import combinations
from pathlib import Path
from typing import TYPE_CHECKING

import prune
import prune_bases
import pytest
from prune_bases import IMAGES, due, pinned, proposed, released

if TYPE_CHECKING:
    from collections.abc import Callable, Iterator

PATH = "/orgs/tbhb-dev/packages/container/afakt-base-alpine"
SHALLOW = ("git", "rev-parse", "--is-shallow-repository")
FETCH = ("git", "fetch", "--quiet", "origin", "main")
LOG = (
    *("git", "log", "--first-parent", "--format=", "--patch", "FETCH_HEAD"),
    *("--", ":(glob)**/images.txt"),
)
FETCH_TAGS = ("git", "fetch", "--quiet", "origin", "+refs/tags/v*:refs/tags/v*")
TAGS = ("git", "tag", "--list", "v*")
TREE = ("git", "ls-tree", "-rz", "--format=%(objectname) %(path)")
PIN_FILE = ("git", "cat-file", "blob", "b2")
PULLS = (
    *("gh", "pr", "list", "--repo=tbhb-dev/afakt", "--state=open", "--limit=10000"),
    "--json=headRefOid,isCrossRepository",
)
HEAD_FETCH = ("git", "fetch", "--quiet", "origin", "c1")
HEAD_PIN_FILE = ("git", "cat-file", "blob", "b3")
COMMITS = ("git", "log", "--all", "--format=%H %ct")
COUNT = ("gh", "api", PATH, "--jq", ".version_count")
LIST = ("gh", "api", "--paginate", "--slurp", f"{PATH}/versions?per_page=100")
FETCH_MANIFEST = ("oras", "manifest", "fetch")
IMAGE = "ghcr.io/tbhb-dev/afakt-base-alpine@"


def digest(count: int) -> str:
    return f"sha256:{count:064x}"


def pull(head: str, *, fork: bool = False) -> dict[str, str | bool]:
    return {"headRefOid": head, "isCrossRepository": fork}


class Registry:
    """Answers for git, gh and oras about one package, and records deletions.

    The number of a version is its ID and its digest.
    """

    def __init__(self) -> None:
        self.package = "base-alpine"
        self.versions: dict[int, dict] = {}
        self.indexes: dict[str, list[dict]] = {}
        self.layers: dict[str, list[dict]] = {}
        self.now = datetime.now(UTC).replace(microsecond=0)
        self.commits: dict[str, float] = {}
        self.read: list[str] = []
        self.deleted: list[int] = []
        self.gone: set[str] = set()  # What any run deleted.
        self.stop_after = 1000
        self.after: dict[tuple[str, ...], Callable[[], None]] = {}
        self.answers: dict[tuple[str, ...], str | None] = {
            SHALLOW: "false\n",
            FETCH: "",
            LOG: f"-ghcr.io/tbhb-dev/afakt-base-alpine@{digest(900)}\n",
            FETCH_TAGS: "",
            TAGS: "v1\nv2\n",
            (*TREE, "v1"): "b1 README.md\0",
            (*TREE, "v2"): "b1 README.md\0b2 moved/images.txt\0",
            PIN_FILE: f"{digest(901)}\n",
            PULLS: json.dumps([pull("c1")]),
            HEAD_FETCH: "",
            (*TREE, "c1"): "b3 images.txt\0",
            HEAD_PIN_FILE: "",
        }

    def __call__(self, *args: str, **_: object) -> str:
        answer = self.answers.get(args, self.answer(args))
        if answer is None:
            raise subprocess.CalledProcessError(1, args)
        if event := self.after.get(args):
            event()
        return answer

    def answer(self, args: tuple[str, ...]) -> str | None:
        # The constants name base-alpine, whichever package the registry has.
        args = tuple(arg.replace(self.package, "base-alpine") for arg in args)
        if args == COMMITS:
            ages = self.commits.items()
            now = self.now.timestamp()
            return "".join(f"{c:0<40} {int(now - 86400 * a)}\n" for c, a in ages)
        if args == COUNT:
            return f"{len(self.versions)}\n"
        if args == LIST:
            versions = list(self.versions.values())
            # The last version of a page is on the next one, too.
            return json.dumps([versions[:2], versions[1:]])
        # The registry no longer has a deleted manifest, so reading one fails.
        stored = args[:3] == FETCH_MANIFEST and args[3] not in self.gone
        if stored and FETCH_MANIFEST not in self.answers:
            name = args[3].removeprefix(IMAGE)
            self.read.append(name)
            # An image that isn't an index has no manifests.
            index = self.indexes.get(name)
            layers = self.layers.get(name, [])
            return json.dumps({"manifests": index} if index else {"layers": layers})
        if "DELETE" in args and len(self.deleted) < self.stop_after:
            self.deleted.append(int(args[-1].removeprefix(f"{PATH}/versions/")))
            del self.versions[self.deleted[-1]]
            self.gone.add(f"{IMAGE}{digest(self.deleted[-1])}")
            return ""
        return None

    def tag(self, count: int, days: float) -> str:
        """Add the commit of a build, and return the build's tag."""
        self.commits[f"{count:07x}"] = days
        return f"v0.1.0-dev.{count}_{count:07x}"

    def add(self, count: int, days: float, *tags: str) -> None:
        created = self.now - timedelta(days=days)
        self.versions[count] = {
            "id": count,
            "name": digest(count),
            "created_at": f"{created:%Y-%m-%dT%H:%M:%SZ}",
            "metadata": {"container": {"tags": list(tags)}},
        }

    def sign(self, count: int, days: float) -> list[int]:
        """Add the bundle and the signature index of a version."""
        self.add(count + 1, days)
        self.add(count + 2, days, digest(count).replace(":", "-"))
        self.indexes[digest(count + 2)] = [{"digest": digest(count + 1)}]
        return [count + 1, count + 2]

    def publish(self, count: int, days: float, *tags: str) -> list[int]:
        """Add a signed base image, and return its versions in the order they go."""
        self.add(count, days, *(tags or (self.tag(count, days),)))
        self.sign(count, days)
        self.indexes[digest(count)] = []
        for platform in (count + 3, count + 6):
            self.add(platform, days)
            self.sign(platform, days)
            self.indexes[digest(count)].append({"digest": digest(platform)})
        signatures = [count + n for n in (1, 2, 4, 5, 7, 8)]
        return [count, count + 3, count + 6, *signatures]

    def weigh(self, count: int, gigabytes: int, blob: str = "") -> None:
        """Give a version a layer, its own one unless it names a shared blob."""
        layer = {"digest": blob or digest(count), "size": gigabytes * 10**9}
        self.layers[digest(count)] = [layer]

    def wait(self, days: int) -> None:
        """Let time pass for every version and commit."""
        for version in self.versions.values():
            created = datetime.fromisoformat(version["created_at"])
            version["created_at"] = (created - timedelta(days=days)).isoformat()
        self.commits = {commit: age + days for commit, age in self.commits.items()}

    def prune(self, *args: str) -> list[int]:
        """Run the script and return what it deleted."""
        sys.argv = ["prune_bases.py", self.package, *args]
        self.deleted = []
        prune_bases.main()
        return self.deleted


@pytest.fixture
def registry() -> Iterator[Registry]:
    fake = Registry()
    real_output, real_argv = prune.output, sys.argv
    prune.output = prune_bases.output = fake
    yield fake
    prune.output = prune_bases.output = real_output
    sys.argv = real_argv


def test_an_old_image_goes_with_all_that_belongs_to_it(registry: Registry) -> None:
    old = registry.publish(10, 30.1)
    kept = registry.publish(20, 29.9)
    registry.add(30, 400)  # Without a signature, nothing shows what this is.
    assert registry.prune() == old
    assert set(registry.versions) == {*kept, 30}


@pytest.mark.parametrize(
    ("created", "newest", "goes"),
    [(71, 31, True), (71, 29.9, False), (45, 5, False), (29.9, 31, False)],
)
def test_the_age_counts_from_the_newest_tag_or_a_later_creation(
    registry: Registry, created: float, newest: float, *, goes: bool
) -> None:
    # As text, the count 9 would come after 10.
    tags = registry.tag(10, newest), registry.tag(9, 71)
    old = registry.publish(10, created, *tags)
    # The image goes first, although its platform manifests are older.
    assert registry.prune() == (old if goes else [])


def test_an_image_whose_newest_commit_is_unknown_stays(
    registry: Registry, capsys: pytest.CaptureFixture[str]
) -> None:
    registry.publish(10, 400, registry.tag(1, 400), "v0.1.0-dev.2_abcdef0")
    old = registry.publish(20, 400)
    assert registry.prune() == old
    assert "newest tag's commit is unknown: 1\n" in capsys.readouterr().out


@pytest.mark.parametrize(
    ("days", "pin", "goes"), [(1.1, 900, True), (0.9, 900, False), (400, 10, False)]
)
def test_a_signature_without_its_image_goes_after_a_day_unless_pinned(
    registry: Registry, days: float, pin: int, *, goes: bool
) -> None:
    signature = registry.sign(10, days)
    registry.answers[LOG] = digest(pin)
    assert registry.prune() == (signature if goes else [])


# A pinned index keeps all of its image, and a pinned platform outlasts its index.
@pytest.mark.parametrize(("pinned", "kept"), [(10, 9), (13, 3)])
@pytest.mark.parametrize("source", [LOG, PIN_FILE, HEAD_PIN_FILE])
def test_a_pin_keeps_what_belongs_to_it(
    registry: Registry, source: tuple[str, ...], pinned: int, kept: int
) -> None:
    old = registry.publish(10, 400)
    registry.answers[source] = digest(pinned)
    assert registry.prune() == [n for n in old if n not in range(pinned, pinned + kept)]


def test_a_pin_that_merges_during_a_run_counts(registry: Registry) -> None:
    registry.publish(10, 400)
    registry.answers[HEAD_PIN_FILE] = digest(10)

    def merge() -> None:
        registry.answers |= {PULLS: "[]", LOG: digest(10)}

    # It merges right after the script's first look at either of the two.
    registry.after = {PULLS: merge, LOG: merge}
    assert not registry.prune()


@pytest.mark.parametrize("newest", [1, None])
def test_a_platform_that_a_kept_index_lists_stays(
    registry: Registry, newest: float | None
) -> None:
    old = registry.publish(10, 400)
    tag = registry.tag(20, newest) if newest else "v0.1.0-dev.20_abcdef0"
    registry.publish(20, 400, tag)
    registry.indexes[digest(20)].append({"digest": digest(13)})
    assert registry.prune() == [n for n in old if n not in (13, 14, 15)]


def test_a_platform_goes_if_every_index_that_lists_it_goes(registry: Registry) -> None:
    old = [*registry.publish(10, 400), *registry.publish(20, 400)]
    registry.indexes[digest(20)].append({"digest": digest(13)})
    assert sorted(registry.prune()) == sorted(old)


@pytest.mark.parametrize("tag", ["latest", "next", "stable"])
def test_another_tag_keeps_all_of_an_image(registry: Registry, tag: str) -> None:
    registry.publish(10, 400, registry.tag(1, 400), tag)
    assert not registry.prune()


def test_old_next_image_goes_and_unknown_next_commit_stays(registry: Registry) -> None:
    old = registry.publish(10, 30.1, f"next-{registry.tag(10, 30.1)}")
    kept = registry.publish(20, 29.9, f"next-{registry.tag(20, 29.9)}")
    unknown = registry.publish(30, 400, "next-v0.1.0-dev.30_abcdef0")
    assert registry.prune() == old
    assert set(registry.versions) == {*kept, *unknown}


def test_ceiling_keeps_newest_of_today_and_newest_next(registry: Registry) -> None:
    old_today = registry.publish(10, 6, registry.tag(10, 6))
    new_today = registry.publish(20, 5, registry.tag(20, 5))
    old_next = registry.publish(30, 4, f"next-{registry.tag(30, 4)}")
    new_next = registry.publish(40, 3, f"next-{registry.tag(40, 3)}")
    for platform in (13, 23, 33, 43):
        registry.weigh(platform, 11)
    assert registry.prune() == [*old_today, *old_next]
    assert set(registry.versions) == {*new_today, *new_next}


def test_pinned_next_image_stays_under_ceiling(registry: Registry) -> None:
    pinned_next = registry.publish(10, 5, f"next-{registry.tag(10, 5)}")
    old_next = registry.publish(20, 4, f"next-{registry.tag(20, 4)}")
    new_next = registry.publish(30, 3, f"next-{registry.tag(30, 3)}")
    registry.answers[PIN_FILE] = digest(10)
    for platform in (13, 23, 33):
        registry.weigh(platform, 10)
    assert registry.prune() == old_next
    assert set(registry.versions) == {*pinned_next, *new_next}


def test_the_newest_and_a_pinned_next_hyperv_image_stay(registry: Registry) -> None:
    registry.package = "vm-base-hyperv-amd64"
    today = registry.publish(10, 40, "latest", registry.tag(10, 40))
    pinned_next = registry.publish(20, 39, f"next-{registry.tag(20, 39)}")
    old_next = registry.publish(30, 38, f"next-{registry.tag(30, 38)}")
    new_next = registry.publish(40, 37, "next", f"next-{registry.tag(40, 37)}")
    registry.answers[PIN_FILE] = digest(20)
    assert registry.prune() == old_next
    assert set(registry.versions) == {*today, *pinned_next, *new_next}


def test_a_running_publication_loses_nothing(registry: Registry) -> None:
    registry.publish(10, 0.1)
    versions = registry.versions
    for size in range(10):
        for subset in combinations(versions, size):
            registry.versions = {count: versions[count] for count in subset}
            assert not registry.prune()


@pytest.mark.parametrize("stop", range(9))
def test_a_later_run_finishes_an_interrupted_one(registry: Registry, stop: int) -> None:
    old = registry.publish(10, 31)
    kept = registry.publish(20, 1)
    registry.stop_after = stop
    with pytest.raises(subprocess.CalledProcessError):
        registry.prune()
    assert registry.deleted == old[:stop]
    registry.stop_after = 1000
    assert sorted(registry.prune()) == sorted(old[stop:])
    assert set(registry.versions) == set(kept)


# The ceiling takes young images, so an interrupted run leaves young manifests.
@pytest.mark.parametrize("stop", range(9))
def test_a_later_run_reads_what_an_interrupted_ceiling_run_left(
    registry: Registry, stop: int
) -> None:
    old = registry.publish(10, 5)
    kept = registry.publish(20, 4, registry.tag(20, 4), "latest")
    for platform in (13, 23):
        registry.weigh(platform, 15)
    registry.stop_after = stop
    with pytest.raises(subprocess.CalledProcessError):
        registry.prune()
    assert registry.deleted == old[:stop]
    registry.stop_after = 1000
    registry.prune()
    assert set(kept) <= set(registry.versions)
    registry.wait(30)  # Only their age shows that the manifests are left over.
    registry.prune()
    assert set(registry.versions) == set(kept)


def test_a_run_deletes_300_versions_at_most(
    registry: Registry, capsys: pytest.CaptureFixture[str]
) -> None:
    bundle, index = registry.sign(1000, 400)
    registry.sign(1010, 300)
    for count in range(1, 300):
        days = 400 - count / 10
        registry.add(count, days, registry.tag(count, days))
    assert registry.prune() == [*range(1, 300), bundle]
    assert "wait for a later run: 2\n" in capsys.readouterr().out
    assert registry.read[299:] == [digest(index)]  # After the 299 images.


@pytest.mark.parametrize(("bundles", "reads"), [(1, 150), (0, 300)])
def test_a_run_reads_only_the_signatures_that_it_takes(
    registry: Registry, bundles: int, reads: int
) -> None:
    for count in range(1000, 2000, 3):
        bundle, _ = registry.sign(count, 400)
        if not bundles:
            del registry.versions[bundle]
    assert len(registry.prune()) == 300
    assert len(registry.read) == reads


@pytest.mark.parametrize(
    ("command", "answer"),
    [
        (SHALLOW, "true\n"),
        (LOG, ""),
        (TAGS, ""),
        (PIN_FILE, ""),
        (COUNT, "10\n"),
        *((command, None) for command in (SHALLOW, FETCH, LOG, FETCH_TAGS, TAGS)),
        (COMMITS, None),
        *((command, None) for command in ((*TREE, "v1"), PIN_FILE)),
        *((command, None) for command in (PULLS, HEAD_FETCH, (*TREE, "c1"))),
        (HEAD_PIN_FILE, None),
        *((command, None) for command in (COUNT, LIST, FETCH_MANIFEST)),
        ((*FETCH_MANIFEST, f"{IMAGE}sha256:{13:064x}"), None),  # One platform.
        ((*FETCH_MANIFEST, f"{IMAGE}sha256:{12:064x}"), None),  # A signature's.
    ],
)
def test_an_unclear_answer_deletes_nothing(
    registry: Registry, command: tuple[str, ...], answer: str | None
) -> None:
    registry.publish(10, 400)
    registry.answers[command] = answer
    with pytest.raises((SystemExit, subprocess.CalledProcessError)):
        registry.prune()
    assert not registry.deleted


def test_a_dry_run_only_reports(
    registry: Registry,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    page = tmp_path / "summary"
    monkeypatch.setenv("GITHUB_STEP_SUMMARY", str(page))
    registry.publish(10, 400)
    registry.sign(20, 2)
    registry.sign(30, 3)
    registry.publish(40, 400)
    registry.answers[PIN_FILE] = digest(40)
    dates = {
        count: found["created_at"].replace("Z", "+00:00")
        for count, found in registry.versions.items()
    }
    assert not registry.prune("--dry-run")
    summary, _, listing = capsys.readouterr().out.partition("\n\nwould delete ")
    assert page.read_text() == f"{summary}\n"
    title, _, _, _, *lines = summary.splitlines()
    assert title == "## afakt-base-alpine: 13 of 22 versions go"
    assert lines == [
        f"| Images | 1 | {dates[10]} | {dates[10]} |",
        f"| Platform manifests | 2 | {dates[13]} | {dates[13]} |",
        f"| Signature entries of these | 6 | {dates[11]} | {dates[11]} |",
        f"| Signature entries without an image | 4 | {dates[31]} | {dates[21]} |",
        "",
        "- Images and platform manifests that stay because of a pin: 3",
        "- Images that stay because their newest tag's commit is unknown: 0",
        "- Images, manifests and signatures that wait for a later run: 0",
        "- Bytes of the images now: 0",
        "- Bytes after the age rule: 0",
        "- Bytes after the ceiling: 0",
        "- Images that the ceiling takes: 0",
        "- Newest image that the ceiling takes: -",
    ]
    assert len(listing.splitlines()) == 13
    image = f"{dates[10]} image {digest(10)} v0.1.0-dev.10_000000a"
    assert listing.startswith(f"{PATH}/versions/10 {image}\n")


def test_over_the_ceiling_the_oldest_published_images_go(
    registry: Registry, capsys: pytest.CaptureFixture[str]
) -> None:
    registry.publish(10, 20, registry.tag(10, 1))  # Created first, published last.
    old = registry.publish(20, 3)
    registry.publish(30, 2)
    for platform in (13, 23, 33):
        registry.weigh(platform, 9)
    created = registry.versions[20]["created_at"].replace("Z", "+00:00")
    assert registry.prune() == old
    out = capsys.readouterr().out
    assert "Bytes of the images now: 27000000000\n" in out
    assert "Bytes after the age rule: 27000000000\n" in out
    assert "Bytes after the ceiling: 18000000000\n" in out
    assert "Images that the ceiling takes: 1\n" in out
    assert f"Newest image that the ceiling takes: {created}\n" in out
    assert "still over" not in out


def test_what_always_stays_can_hold_a_package_over(
    registry: Registry,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    page = tmp_path / "summary"
    monkeypatch.setenv("GITHUB_STEP_SUMMARY", str(page))
    registry.publish(10, 5)  # Pinned.
    registry.publish(20, 6, registry.tag(20, 6), "latest")
    registry.publish(30, 7, "v0.1.0-dev.30_abcdef0")  # Unknown commit.
    old = registry.publish(40, 4)
    registry.publish(50, 3)  # The newest.
    registry.answers[PIN_FILE] = digest(10)
    for platform in (13, 23, 33, 43, 53):
        registry.weigh(platform, 6)
    assert registry.prune() == old
    over = "Bytes still over the ceiling, in images that stay: 4000000000\n"
    assert over in page.read_text()
    assert over in capsys.readouterr().out


def test_the_next_image_goes_instead_of_a_pinned_one(registry: Registry) -> None:
    registry.publish(10, 5)
    old = registry.publish(20, 4)
    registry.publish(30, 3)
    registry.answers[PIN_FILE] = digest(10)
    for platform in (13, 23, 33):
        registry.weigh(platform, 10)
    assert registry.prune() == old


def test_a_shared_blob_counts_once(registry: Registry) -> None:
    for image, days in ((10, 3), (20, 2)):
        registry.publish(image, days)
        registry.weigh(image + 3, 15, "base")
    assert not registry.prune()


def test_a_manifest_that_a_staying_image_lists_stays(registry: Registry) -> None:
    old = registry.publish(10, 3)
    registry.publish(20, 2)
    registry.indexes[digest(10)].append({"digest": digest(23)})
    registry.weigh(13, 9)
    registry.weigh(23, 15)
    assert registry.prune() == old


def test_a_manifest_of_two_taken_images_follows_the_newer(registry: Registry) -> None:
    old = [*registry.publish(10, 4), *registry.publish(20, 3)]
    registry.publish(30, 2)
    registry.indexes[digest(20)].append({"digest": digest(13)})
    for platform in (13, 23, 33):
        registry.weigh(platform, 15)
    deleted = registry.prune()
    assert sorted(deleted) == sorted(old)
    # Else an interrupted run leaves an index with a manifest that nothing reads.
    assert deleted.index(20) < deleted.index(13)


def test_the_cut_takes_an_image_with_its_manifests_or_not_at_all(
    registry: Registry, capsys: pytest.CaptureFixture[str]
) -> None:
    for count in (1, 2):
        registry.add(count, 400, registry.tag(count, 400))
    # 33 images fill 297 of the 300 deletions, so the next one crosses the cut.
    images = [registry.publish(100 + 10 * n, 20 - n / 10) for n in range(35)]
    for n in range(35):
        registry.weigh(103 + 10 * n, 19)
    assert registry.prune() == [1, 2, *(v for image in images[:33] for v in image)]
    assert "wait for a later run: 3\n" in capsys.readouterr().out
    assert registry.prune() == images[33]
    assert set(registry.versions) == set(images[34])


# The five starts are every place in the turns, and the last is a later round.
@pytest.mark.parametrize("first", [1, 2, 3, 4, 5, 998])
def test_five_runs_in_a_row_take_each_package_once(first: int) -> None:
    assert sorted(map(due, range(first, first + 5))) == sorted(IMAGES)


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


def test_every_pin_of_a_release_counts(
    main: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    pin(main, 1)
    git(main, "tag", "v1")
    git(main, "switch", "--quiet", "--create", "release")
    pin(main, 2, "moved/images.txt")
    git(main, "tag", "v2")
    git(main, "switch", "--quiet", "main")
    checkout(main, monkeypatch, "--single-branch", "--no-tags")
    assert pinned() == {digest(1)}
    assert released() == {digest(1), digest(2)}


def test_every_open_pull_request_counts_unless_from_a_fork(
    main: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    pin(main, 1)
    checkout(main, monkeypatch)
    pulls = []
    for count, fork in ((2, False), (3, False), (4, True)):
        git(main, "switch", "--quiet", "--create", f"change-{count}", "main")
        pin(main, count, "moved/images.txt")  # The clone gets it only from the fetch.
        head = prune.output("git", "-C", str(main), "rev-parse", "HEAD").strip()
        pulls.append(pull(head, fork=fork))
    real = prune.output

    def output(*args: str) -> str:
        return json.dumps(pulls) if args[0] == "gh" else real(*args)

    monkeypatch.setattr(prune_bases, "output", output)
    assert proposed() == {digest(count) for count in (1, 2, 3)}


def test_a_release_with_an_unreadable_pin_file_is_refused(
    main: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    pin(main, 1)
    git(main, "tag", "v1")
    pin(main, 2)
    git(main, "tag", "v2")
    git(main, "remote", "add", "origin", str(main))
    monkeypatch.chdir(main)
    assert released() == {digest(1), digest(2)}
    blob = prune.output("git", "rev-parse", "v1:images.txt").strip()
    (main / ".git/objects" / blob[:2] / blob[2:]).unlink()
    with pytest.raises(subprocess.CalledProcessError) as caught:
        released()
    assert caught.value.cmd == ("git", "cat-file", "blob", blob)


def test_a_shallow_clone_is_refused(
    main: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    pin(main, 1)
    pin(main, 2)
    checkout(main, monkeypatch, "--depth=1")
    with pytest.raises(SystemExit, match="incomplete"):
        pinned()


@pytest.mark.parametrize(
    ("folder", "count"),
    [
        ("internal/adapter/outbound/vmimage", 3),
        (
            "internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor/boottest",
            1,
        ),
    ],
)
def test_each_pin_file_counts(
    main: Path, monkeypatch: pytest.MonkeyPatch, folder: str, count: int
) -> None:
    # Under another name, the file's images would expire.
    source = Path(prune_bases.__file__).parents[2] / folder
    shutil.copytree(source, main / folder)
    commit(main)
    checkout(main, monkeypatch)
    assert len(pinned()) == count


def run_script(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """Run the script as the job does, with stand-ins for git and gh."""
    git_answer = (
        "case $1 in rev-parse) echo false ;; tag) echo v1 ;; "
        "ls-tree) echo 'b1 images.txt' | tr '\\n' '\\0' ;; "
        f"log | cat-file) echo {digest(1)} 1 ;; esac"
    )
    gh_answer = "case $3 in --jq) echo 0 ;; *) echo '[]' ;; esac"
    for name, answer in (("gh", gh_answer), ("git", git_answer)):
        tool = tmp_path / name
        tool.write_text(f"#!/bin/sh\n{answer}\n")
        tool.chmod(0o755)
    monkeypatch.setenv("PATH", f"{tmp_path}{os.pathsep}{os.environ['PATH']}")
    monkeypatch.delenv("GITHUB_STEP_SUMMARY", raising=False)
    real_argv, sys.argv = sys.argv, ["prune_bases.py"]
    try:
        runpy.run_path(prune_bases.__file__, run_name="__main__")
    finally:
        sys.argv = real_argv


def test_the_script_takes_the_package_of_its_run_number(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    for run in range(17, 22):
        monkeypatch.setenv("GITHUB_RUN_NUMBER", str(run))
        run_script(tmp_path, monkeypatch)
    listed = re.findall(r"^## afakt-(\S+):", capsys.readouterr().out, re.MULTILINE)
    assert sorted(listed) == sorted(IMAGES)


def test_without_a_run_number_the_script_asks_for_an_image(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    monkeypatch.delenv("GITHUB_RUN_NUMBER", raising=False)
    with pytest.raises(SystemExit) as stop:
        run_script(tmp_path, monkeypatch)
    assert stop.value.code == 2
    assert "the argument image is required" in capsys.readouterr().err
