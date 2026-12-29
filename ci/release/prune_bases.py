#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Delete development images 30 days after their last publication.

GitHub's updated_at never differs from created_at, so it doesn't show when main
published the same bytes again. The commit of the newest tag does. An image
whose newest tag has an unknown commit stays.

An image that main or a release ever pinned in an images.txt stays for good,
because an installed afakt can still boot it. An image that an images.txt on the
branch of an open pull request pins stays, because the pin can still merge. The
platform manifests and the signatures of an image go and stay with it. --dry-run
deletes nothing.

cosign signs an index and each of its platform manifests. A signature is two
versions: an untagged bundle, and an index that lists the bundle and has the
signed digest as its tag, because ghcr.io can't list what refers to an image.
If main signs a digest again, the tag moves to the new index. The first index
then stays for good, because only a request for each untagged version finds it.
"""

import argparse
import json
import os
import re
import sys
from concurrent.futures import ThreadPoolExecutor
from datetime import UTC, datetime, timedelta
from itertools import accumulate
from pathlib import Path
from typing import TYPE_CHECKING, Any

from prune import PACKAGES, RELEASE, delete, output

if TYPE_CHECKING:
    from collections.abc import Iterable

IMAGES = (
    "base-alpine",
    "base-ubuntu",
    "vm-base-arm64",
    "vm-base-amd64",
    "vm-base-hyperv-amd64",
)
PINS = ":(glob)**/images.txt"
SIGNATURE = re.compile(r"sha256-([0-9a-f]{64})")
MAX_AGE = timedelta(days=30)
# The image of a younger signature may still be on its way.
SIGNATURE_AGE = timedelta(days=1)
# With the requests for the list, a run stays well below GitHub's 1,000 per hour.
MAX_DELETIONS = 300

type Version = dict[str, Any]
type Versions = dict[str, Version]  # By digest.
# A version to delete: what it is, the image that it belongs to, and itself.
type Entry = tuple[str, str, Version]
# When each digest was last published, without those for which Git can't tell.
type Dates = dict[str, datetime]


def pins_of(commits: Iterable[str]) -> set[str]:
    """Return every digest that a pin file of these commits has."""
    blobs = set()
    for commit in commits:
        tree = output("git", "ls-tree", "-rz", "--format=%(objectname) %(path)", commit)
        files = [entry.partition(" ") for entry in tree.split("\0")]
        blobs |= {blob for blob, _, path in files if Path(path).name == "images.txt"}
    # git grep would be shorter, but it skips a file that it can't read.
    text = "\n".join(output("git", "cat-file", "blob", blob) for blob in blobs)
    return set(re.findall(r"sha256:[0-9a-f]{64}", text))


def proposed() -> set[str]:
    """Return every digest that the branch of an open pull request pins."""
    query = ("--state=open", "--limit=10000", "--json=headRefOid,isCrossRepository")
    pulls = json.loads(output("gh", "pr", "list", "--repo=tbhb-dev/afakt", *query))
    # Anyone can open a pull request from a fork, so a fork has no say.
    heads = [pull["headRefOid"] for pull in pulls if not pull["isCrossRepository"]]
    if heads:
        output("git", "fetch", "--quiet", "origin", *heads)
    return pins_of(heads)


def pinned() -> set[str]:
    """Return every digest that a pin file on main has ever had."""
    if output("git", "rev-parse", "--is-shallow-repository").strip() != "false":
        msg = "The Git history is incomplete and may lack a pin. Deleting nothing."
        raise SystemExit(msg)
    # A run for an older commit doesn't have the newest pin yet.
    output("git", "fetch", "--quiet", "origin", "main")
    log = ("git", "log", "--first-parent", "--format=", "--patch", "FETCH_HEAD")
    pins = set(re.findall(r"sha256:[0-9a-f]{64}", output(*log, "--", PINS)))
    if not pins:
        msg = "No images.txt on main ever pinned an image. Deleting nothing."
        raise SystemExit(msg)
    return pins


def released() -> set[str]:
    """Return every digest that a pin file of a release has."""
    output("git", "fetch", "--quiet", "origin", "+refs/tags/v*:refs/tags/v*")
    pins = pins_of(output("git", "tag", "--list", "v*").split())
    if not pins:
        msg = "No release tag has an images.txt with a pin. Deleting nothing."
        raise SystemExit(msg)
    return pins


def tags_of(version: Version) -> list[str]:
    return version["metadata"]["container"]["tags"]


def last_published(listed: Versions) -> Dates:
    """Return the later of a version's creation and its newest tag's commit."""
    log = output("git", "log", "--all", "--format=%H %ct").splitlines()
    commits = [line.split() for line in log]
    dates = {}
    for digest, version in listed.items():
        created = datetime.fromisoformat(version["created_at"])
        builds = [
            build for tag in tags_of(version) if (build := RELEASE.fullmatch(tag))
        ]
        if not builds:
            dates[digest] = created
            continue
        newest = max(builds, key=lambda build: int(build[1]))
        # If the short hash fits two commits, the later one keeps the image longer.
        times = [int(time) for commit, time in commits if commit.startswith(newest[2])]
        if times:
            dates[digest] = max(created, datetime.fromtimestamp(max(times), UTC))
    return dates


def list_versions(image: str) -> Versions:
    """Return all versions of the package."""
    path = f"{PACKAGES}/afakt-{image}"
    count = int(output("gh", "api", path, "--jq", ".version_count"))
    query = f"{path}/versions?per_page=100"
    pages = json.loads(output("gh", "api", "--paginate", "--slurp", query))
    # A push during the listing can repeat a version on the next page.
    listed = {version["name"]: version for page in pages for version in page}
    if len(listed) < count:
        msg = f"GitHub listed {len(listed)} of {count} versions. Deleting nothing."
        raise SystemExit(msg)
    return listed


def read_indexes(image: str, digests: Iterable[str]) -> dict[str, list[str]]:
    """Return the digests that each manifest lists, none for a single image."""

    def read(digest: str) -> list[str]:
        ref = f"ghcr.io/tbhb-dev/afakt-{image}@{digest}"
        manifest = json.loads(output("oras", "manifest", "fetch", ref))
        return [entry["digest"] for entry in manifest.get("manifests", [])]

    digests = list(digests)
    with ThreadPoolExecutor(8) as pool:
        return dict(zip(digests, pool.map(read, digests), strict=True))


def find_stale(
    listed: Versions,
    signed: Versions,
    pins: set[str],
    dates: Dates,
    now: datetime,
) -> set[str]:
    """Return the images and platform manifests that are old enough to go."""
    return {
        digest
        for digest, version in listed.items()
        if digest in dates
        and dates[digest] < now - MAX_AGE
        and digest not in pins
        and all(RELEASE.fullmatch(tag) for tag in tags_of(version))
        # Nothing but a signature shows what an untagged version is.
        and (tags_of(version) or digest in signed)
    }


def make_entries(
    image: str, listed: Versions, signed: Versions, going: list[str]
) -> tuple[list[Entry], int]:
    """Return what this run takes, in order, and how many digests have to wait."""
    entries: list[Entry] = []
    while going and len(entries) < MAX_DELETIONS:
        # Reading a signature's index costs a request, so read only as many as
        # fill the run if each lists one bundle. Another round makes up for less.
        sizes = accumulate((d in listed) + 2 * (d in signed) for d in going)
        count = 1 + sum(size < MAX_DELETIONS - len(entries) for size in sizes)
        batch, going = going[:count], going[count:]
        indexes = {d: signed[d]["name"] for d in batch if d in signed}
        bundles = read_indexes(image, indexes.values())
        for digest in batch:
            kind = "orphaned signature of"
            if digest in listed:
                kind = "signature of"
                what = "image" if tags_of(listed[digest]) else "platform manifest"
                entries.append((what, digest, listed[digest]))
            if index := indexes.get(digest):
                found = [listed[name] for name in bundles[index] if name in listed]
                # A later run finds the bundles by their index, so it goes last.
                parts = [*(part for part in found if not tags_of(part)), listed[index]]
                entries += [(kind, digest, part) for part in parts]
    late = {digest for _, digest, _ in entries[MAX_DELETIONS:]}
    return entries[:MAX_DELETIONS], len(late) + len(going)


def make_plan(
    image: str, listed: Versions, pins: set[str], dates: Dates, now: datetime
) -> tuple[list[Entry], dict[str, int]]:
    """Return what goes, in order, and the counts of what stays or waits."""
    signed = {
        f"sha256:{match[1]}": version
        for version in listed.values()
        if len(tags := tags_of(version)) == 1
        and (match := SIGNATURE.fullmatch(tags[0]))
    }
    stale = find_stale(listed, signed, pins, dates, now)
    indexes = pins & listed.keys()
    # An index that stays can share a platform manifest with one that goes.
    if not all(tags_of(listed[digest]) for digest in stale):
        indexes |= {
            digest
            for digest in listed.keys() - stale
            if not all(SIGNATURE.fullmatch(tag) for tag in tags_of(listed[digest]))
        }
    platforms = read_indexes(image, indexes)
    stale.difference_update(*platforms.values())
    held = pins.union(*(platforms[digest] for digest in pins & platforms.keys()))
    signatures = {
        digest: dates[signed[digest]["name"]]
        for digest in signed.keys() - listed.keys() - held
    }
    orphans = {d for d, date in signatures.items() if date < now - SIGNATURE_AGE}
    # A platform manifest can be older than its image, but never goes before it.
    going = sorted(stale, key=lambda d: (not tags_of(listed[d]), dates[d], d))
    going += sorted(orphans, key=lambda digest: (signatures[digest], digest))
    entries, waiting = make_entries(image, listed, signed, going)
    kept = len(held & listed.keys())
    unknown = len(listed.keys() - dates.keys())
    return entries, {
        "Images and platform manifests that stay because of a pin": kept,
        "Images that stay because their newest tag's commit is unknown": unknown,
        "Images, manifests and signatures that wait for a later run": waiting,
    }


def summarize(
    title: str, entries: list[Entry], dates: Dates, counts: dict[str, int]
) -> str:
    lines = [
        f"## {title}",
        "",
        "| What | Versions | Oldest | Newest |",
        "| --- | --- | --- | --- |",
    ]
    for label, kind in (
        ("Images", "image"),
        ("Platform manifests", "platform manifest"),
        ("Signature entries of these", "signature of"),
        ("Signature entries without an image", "orphaned signature of"),
    ):
        found = [
            dates[version["name"]].isoformat()
            for what, _, version in entries
            if what == kind
        ]
        oldest, newest = min(found, default="-"), max(found, default="-")
        lines.append(f"| {label} | {len(found)} | {oldest} | {newest} |")
    lines += ["", *(f"- {label}: {count}" for label, count in counts.items()), ""]
    return "\n".join(lines)


def due(now: datetime) -> str:
    """Return the image whose turn it is in this hour."""
    return IMAGES[int(now.timestamp()) // 3600 % len(IMAGES)]


def main() -> None:
    now = datetime.now(UTC)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", nargs="?", choices=IMAGES, default=due(now))
    parser.add_argument("--dry-run", action="store_true", help="delete nothing")
    args = parser.parse_args()
    # A pull request can merge during the run. Read the open ones before main.
    pins = proposed() | pinned() | released()
    listed = list_versions(args.image)
    dates = last_published(listed)
    entries, counts = make_plan(args.image, listed, pins, dates, now)
    title = f"afakt-{args.image}: {len(entries)} of {len(listed)} versions are old"
    summary = summarize(title, entries, dates, counts)
    sys.stdout.write(f"{summary}\n")
    if page := os.environ.get("GITHUB_STEP_SUMMARY"):
        with Path(page).open("a", encoding="utf-8") as file:
            file.write(summary)
    for kind, subject, version in entries:
        path = f"{PACKAGES}/afakt-{args.image}/versions/{version['id']}"
        date = dates[version["name"]].isoformat()
        note = " ".join([date, kind, subject, *tags_of(version)])
        delete(path, note, dry_run=args.dry_run)
        if not args.dry_run:
            sys.stdout.write(f"deleted {path} {note}\n")


if __name__ == "__main__":
    main()
