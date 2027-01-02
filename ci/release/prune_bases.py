#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Delete old development images, and the oldest ones of a package that's too big.

An image goes 30 days after its last publication. The images that stay in a
package hold at most CEILING bytes of blobs, so over it the oldest go first,
whatever their age. The newest image stays at any size.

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
from datetime import UTC, datetime, timedelta
from itertools import accumulate
from pathlib import Path
from typing import TYPE_CHECKING

from prune import (
    CEILING,
    PACKAGES,
    blobs,
    children,
    delete,
    list_versions,
    output,
    read_manifests,
    tags_of,
    with_listed,
)

if TYPE_CHECKING:
    from collections.abc import Iterable

    from prune import Manifests, Version

IMAGES = (
    "base-alpine",
    "base-ubuntu",
    "vm-base-arm64",
    "vm-base-amd64",
    "vm-base-hyperv-amd64",
)
PINS = ":(glob)**/images.txt"
# A development image tag, or a next- image tag in the same VM image package.
IMAGE_TAG = re.compile(r"(?:next-)?v\d+\.\d+\.0-dev\.(\d+)_([0-9a-f]{7,40})")
SIGNATURE = re.compile(r"sha256-([0-9a-f]{64})")
MAX_AGE = timedelta(days=30)
# The image of a younger signature may still be on its way.
SIGNATURE_AGE = timedelta(days=1)
# With the requests for the list, a run stays well below GitHub's 1,000 per hour.
MAX_DELETIONS = 300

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


def last_published(listed: Versions) -> Dates:
    """Return the later of a version's creation and its newest tag's commit."""
    log = output("git", "log", "--all", "--format=%H %ct").splitlines()
    commits = [line.split() for line in log]
    dates = {}
    for digest, version in listed.items():
        created = datetime.fromisoformat(version["created_at"])
        builds = [
            build for tag in tags_of(version) if (build := IMAGE_TAG.fullmatch(tag))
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


def list_all(image: str) -> Versions:
    """Return all versions of the package."""
    listed, count = list_versions(f"afakt-{image}")
    if len(listed) < count:
        msg = f"GitHub listed {len(listed)} of {count} versions. Deleting nothing."
        raise SystemExit(msg)
    return listed


def read_indexes(image: str, digests: Iterable[str]) -> dict[str, list[str]]:
    """Return the digests that each manifest lists, none for a single image."""
    found = read_manifests(f"afakt-{image}", digests)
    return {digest: children(manifest) for digest, manifest in found.items()}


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
        and all(IMAGE_TAG.fullmatch(tag) for tag in tags_of(version))
        # Nothing but a signature shows what an untagged version is.
        and (tags_of(version) or digest in signed)
    }


def make_entries(
    image: str, listed: Versions, signed: Versions, units: list[list[str]]
) -> tuple[list[Entry], int]:
    """Return what this run takes, in order, and how many digests have to wait.

    A unit is an image and then its manifests, or a single other digest.
    """
    entries: list[Entry] = []
    followers = {("platform manifest", d) for unit in units for d in unit[1:]}
    while units and len(entries) < MAX_DELETIONS:
        # Reading a signature's index costs a request, so read only as many as
        # fill the run if each lists one bundle. Another round makes up for less.
        sizes = accumulate(
            sum((d in listed) + 2 * (d in signed) for d in unit) for unit in units
        )
        count = 1 + sum(size < MAX_DELETIONS - len(entries) for size in sizes)
        batch, units = units[:count], units[count:]
        indexes = {d: signed[d]["name"] for unit in batch for d in unit if d in signed}
        bundles = read_indexes(image, indexes.values())
        for unit in batch:
            entries += [
                ("image" if tags_of(listed[d]) else "platform manifest", d, listed[d])
                for d in unit
                if d in listed
            ]
            for digest in unit:
                if index := indexes.get(digest):
                    kind = f"{'' if digest in listed else 'orphaned '}signature of"
                    found = [listed[name] for name in bundles[index] if name in listed]
                    # A later run finds bundles by their index, so it goes last.
                    parts = [p for p in found if not tags_of(p)] + [listed[index]]
                    entries += [(kind, digest, part) for part in parts]
    cut = min(MAX_DELETIONS, len(entries))
    # Without its image, nothing shows that a young manifest is left over, so a
    # run takes an image with all of its manifests or not at all.
    while cut < len(entries) and entries[cut][:2] in followers:
        cut -= 1
    late = {digest for _, digest, _ in entries[cut:]}
    return entries[:cut], len(late) + sum(map(len, units))


def may_go(listed: Versions, images: set[str], dates: Dates) -> list[str]:
    """Return the images that the ceiling may take, oldest first.

    It never takes the newest image of either kind, one of unknown date, or one
    with another tag.
    """

    def age(digest: str) -> tuple[datetime, str]:
        return dates[digest], digest

    def is_next(digest: str) -> bool:
        tags = tags_of(listed[digest])
        return bool(tags) and all(
            tag == "next" or tag.startswith("next-") for tag in tags
        )

    dated = images & dates.keys()
    newest = {
        max((d for d in dated if is_next(d) == kind), key=age, default=None)
        for kind in (False, True)
    }
    return sorted(
        (
            digest
            for digest in images - newest
            if digest in dates
            and all(IMAGE_TAG.fullmatch(tag) for tag in tags_of(listed[digest]))
        ),
        key=age,
    )


def over_size(
    package: str, free: list[str], roots: set[str], known: Manifests
) -> list[str]:
    """Return the first of the free images that go, so that the roots fit."""
    count = 0
    while count < len(free):
        staying = with_listed(package, roots - set(free[:count]), known)
        if sum(blobs(staying, known).values()) <= CEILING:
            break
        count += 1
    return free[:count]


def make_plan(
    image: str, listed: Versions, pins: set[str], dates: Dates, now: datetime
) -> tuple[list[Entry], dict[str, int | str]]:
    """Return what goes, in order, and the sizes and counts to report."""
    package = f"afakt-{image}"
    signed = {
        f"sha256:{match[1]}": version
        for version in listed.values()
        if len(tags := tags_of(version)) == 1
        and (match := SIGNATURE.fullmatch(tags[0]))
    }
    images = {
        digest
        for digest, version in listed.items()
        if not all(SIGNATURE.fullmatch(tag) for tag in tags_of(version))
    }
    pinned = pins & listed.keys()
    known: Manifests = {}
    with_listed(package, images | pinned, known)  # All at once, so reads overlap.
    stale = find_stale(listed, signed, pins, dates, now)
    held = pins | with_listed(package, pinned, known)
    free = [d for d in may_go(listed, images - stale, dates) if d not in held]
    taken = set(over_size(package, free, images - stale | pinned, known))
    going = (stale & images) | taken
    # An index that stays can share a platform manifest with one that goes.
    kept = with_listed(package, images - going | pinned, known)
    going -= kept
    stale -= kept
    signatures = {
        digest: dates[signed[digest]["name"]]
        for digest in signed.keys() - listed.keys() - held
    }
    orphans = {d for d, date in signatures.items() if date < now - SIGNATURE_AGE}

    def age(digest: str) -> tuple[datetime, str]:
        return dates[digest], digest

    # A manifest that two images share follows the newer one, so that no run
    # leaves an image whose manifest is gone, which no later run could read.
    owners = {
        child: digest
        for digest in sorted(going, key=age)
        for child in with_listed(package, [digest], known) - kept - {digest}
        if child in listed and not tags_of(listed[child])
    }
    units = [
        [digest, *sorted((c for c in owners if owners[c] == digest), key=age)]
        for digest in sorted(going, key=age)
    ]
    # A platform manifest can be older than its image, but never goes before it.
    units += [[digest] for digest in sorted(stale - going - owners.keys(), key=age)]
    units += [[d] for d in sorted(orphans, key=lambda d: (signatures[d], d))]
    entries, waiting = make_entries(image, listed, signed, units)
    now_size, aged_size, left_size = (
        sum(blobs(with_listed(package, roots, known), known).values())
        for roots in (images | pinned, images - stale | pinned, kept)
    )
    newest = max((dates[digest] for digest in taken & going), default=None)
    over = {"Bytes still over the ceiling, in images that stay": left_size - CEILING}
    return entries, {
        "Images and platform manifests that stay because of a pin": len(
            held & listed.keys()
        ),
        "Images that stay because their newest tag's commit is unknown": len(
            listed.keys() - dates.keys()
        ),
        "Images, manifests and signatures that wait for a later run": waiting,
        "Bytes of the images now": now_size,
        "Bytes after the age rule": aged_size,
        "Bytes after the ceiling": left_size,
        "Images that the ceiling takes": len(taken & going),
        "Newest image that the ceiling takes": newest.isoformat() if newest else "-",
        **(over if left_size > CEILING else {}),
    }


def summarize(
    title: str, entries: list[Entry], dates: Dates, counts: dict[str, int | str]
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


def due(run: int) -> str:
    """Return the image whose turn it is in this run of the workflow."""
    # Not by the time: GitHub skips some schedules, and those take no run number.
    return IMAGES[run % len(IMAGES)]


def main() -> None:
    run = os.environ.get("GITHUB_RUN_NUMBER")
    parser = argparse.ArgumentParser(description=__doc__)
    turn = due(int(run)) if run else None
    parser.add_argument("image", nargs="?", choices=IMAGES, default=turn)
    parser.add_argument("--dry-run", action="store_true", help="delete nothing")
    args = parser.parse_args()
    if not args.image:
        parser.error("the argument image is required without GITHUB_RUN_NUMBER")
    # A pull request can merge during the run. Read the open ones before main.
    pins = proposed() | pinned() | released()
    listed = list_all(args.image)
    dates = last_published(listed)
    entries, counts = make_plan(args.image, listed, pins, dates, datetime.now(UTC))
    title = f"afakt-{args.image}: {len(entries)} of {len(listed)} versions go"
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
