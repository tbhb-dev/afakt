#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Expire development releases in main commit-count order.

A release that a newer push canceled has packages and no Git tag. Their
versions go once they're a day old.

The releases that each package keeps also stay within CEILING bytes of blobs.
The oldest go first, and the newest ten stay whatever their size.

A package whose listing is short, or whose manifests can't be read, loses nothing.

A leftover is an untagged version over a day old that no kept list names, such
as a platform of a deleted release. afakt-server loses its leftovers, at most
MAX_LEFTOVERS in a run, and the other packages keep theirs. Releases go first,
and each list before what it names. A failed deletion ends the package's run.
--dry-run deletes nothing, prints what would go, and counts every package's
leftovers.
"""

import argparse
import json
import re
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import UTC, datetime, timedelta
from graphlib import TopologicalSorter
from typing import TYPE_CHECKING, Any

if TYPE_CHECKING:
    from collections.abc import Iterable

PACKAGES = "/orgs/tbhb-dev/packages/container"
# A host can be locked to a version, so its bundle outlasts the other packages.
BUNDLE_AGE = timedelta(days=14)
# A cluster downloads the server's image again when it moves the server to another
# node, or goes back to an older release.
SERVER_AGE = timedelta(days=30)
# A release pushes its Git tag last, so a younger package may still get one.
UNTAGGED_AGE = timedelta(days=1)
# The most that the blobs of one package's releases take, in bytes.
CEILING = 20_000_000_000
# The most leftovers that one run deletes. The job has 20 minutes, and its token
# 1,000 REST requests an hour, which the whole repository shares.
MAX_LEFTOVERS = 100
# ghcr.io can answer "not found" for some minutes for a manifest that it has.
# These are the pauses before each further try, about a minute in all.
PAUSES = (2, 4, 8, 16, 32)
# Git tags have a + before the commit and registry tags a _.
RELEASE = re.compile(r"v\d+\.\d+\.0-dev\.(\d+)[+_]([0-9a-f]{7,40})")

type Version = dict[str, Any]
type Manifests = dict[str, dict[str, Any]]  # By digest.


def output(*args: str, stderr: int | None = None) -> str:
    return subprocess.check_output(args, text=True, stderr=stderr)  # noqa: S603 - fixed executables and validated tags


def versions(path: str) -> list[dict]:
    pages = json.loads(output("gh", "api", "--paginate", "--slurp", path))
    return [version for page in pages for version in page]


def releases() -> dict[str, str]:
    """Map each release's registry tag to its Git tag, newest first."""
    refs = versions("repos/tbhb-dev/afakt/git/matching-refs/tags/v")
    tags = (ref["ref"].removeprefix("refs/tags/") for ref in refs)
    found = sorted(
        ((int(m[1]), tag) for tag in tags if (m := RELEASE.fullmatch(tag))),
        reverse=True,
    )
    # Without the tags, every package would look like a canceled release's.
    if not found:
        msg = "GitHub lists no release tags. Deleting nothing."
        raise SystemExit(msg)
    return {tag.replace("+", "_"): tag for _, tag in found}


def delete(path: str, note: str, *, dry_run: bool) -> None:
    if dry_run:
        sys.stdout.write(f"would delete {path} {note}\n")
    else:
        output("gh", "api", "-X", "DELETE", path)


def tags_of(version: Version) -> list[str]:
    return version["metadata"]["container"]["tags"]


def list_versions(package: str) -> tuple[dict[str, Version], int]:
    """Return a package's versions by digest, and how many GitHub says it has."""
    path = f"{PACKAGES}/{package}"
    count = int(output("gh", "api", path, "--jq", ".version_count"))
    # A push during the listing can repeat a version on the next page.
    listed = versions(f"{path}/versions?per_page=100")
    return {version["name"]: version for version in listed}, count


def read_manifests(package: str, digests: Iterable[str]) -> Manifests:
    """Read manifests from the registry, several at a time."""

    def read(digest: str) -> dict[str, Any]:
        ref = f"ghcr.io/tbhb-dev/{package}@{digest}"
        command = ("oras", "manifest", "fetch", ref)
        pauses = iter(PAUSES)
        while True:
            try:
                return json.loads(output(*command, stderr=subprocess.PIPE))
            except subprocess.CalledProcessError as error:
                sys.stderr.write(error.stderr or "")
                pause = next(pauses, None)
                if pause is None or "not found" not in (error.stderr or ""):
                    raise
                time.sleep(pause)

    digests = list(digests)
    with ThreadPoolExecutor(16) as pool:
        return dict(zip(digests, pool.map(read, digests), strict=True))


def children(manifest: dict[str, Any]) -> list[str]:
    return [entry["digest"] for entry in manifest.get("manifests", [])]


def with_listed(package: str, roots: Iterable[str], known: Manifests) -> set[str]:
    """Return the roots and all that they list, and add what it reads to known."""
    found: set[str] = set()
    level = set(roots)
    while level:
        known |= read_manifests(package, level - known.keys())
        found |= level
        level = {child for d in level for child in children(known[d])} - found
    return found


def blobs(digests: Iterable[str], known: Manifests) -> dict[str, int]:
    """Map each blob of these manifests to its size, so a shared one counts once."""
    return {
        blob["digest"]: blob["size"]
        for digest in digests
        for blob in (*known[digest].get("layers", []), known[digest].get("config"))
        if blob
    }


def numbers_of(version: Version) -> list[int]:
    """Return the commit counts of the releases that a version's tags name."""
    return [int(m[1]) for name in tags_of(version) if (m := RELEASE.fullmatch(name))]


def describe(version: Version) -> str:
    return f"{' '.join(sorted(tags_of(version)))} of {version['created_at']}"


def over_ceiling(
    package: str, staying: dict[str, Version], tagged: dict[str, str], known: Manifests
) -> list[str]:
    """Return the releases over the ceiling, newest first, and print the sizes."""
    numbers = {d: max(found) for d, v in staying.items() if (found := numbers_of(v))}
    with_listed(package, numbers, known)  # All at once, so that reads overlap.
    # The newest ten, and a version that the age rules never take, stay.
    old = tagged.keys() - set(list(tagged)[:10])
    fixed = {d for d in numbers if not set(tags_of(staying[d])) <= old}
    held = blobs(with_listed(package, fixed, known), known)
    over = []
    for digest in sorted(numbers.keys() - fixed, key=numbers.__getitem__, reverse=True):
        held |= blobs(with_listed(package, [digest], known), known)
        if sum(held.values()) > CEILING:
            over.append(digest)
    kept = sorted(numbers.keys() - set(over), key=numbers.__getitem__)
    left = blobs(with_listed(package, kept, known), known)
    sys.stdout.write(
        f"{package}: {len(numbers)} releases with {sum(held.values())} bytes, and "
        f"{len(kept)} with {sum(left.values())} within the ceiling\n"
    )
    if over:
        sys.stdout.write(
            f"{package}: the ceiling takes {len(over)}, "
            f"the newest {describe(staying[over[0]])}\n"
        )
    if kept:
        oldest = describe(staying[kept[0]])
        sys.stdout.write(f"{package}: the oldest release that stays is {oldest}\n")
    return over


def find_leftovers(
    package: str,
    listed: dict[str, Version],
    staying: dict[str, Version],
    known: Manifests,
) -> list[str]:
    """Return the leftovers, each list before what it names, and print their size."""
    # A release pushes its platform images before their list.
    pushed = datetime.now(UTC) - UNTAGGED_AGE
    old = {
        digest
        for digest, version in listed.items()
        if not tags_of(version)
        and datetime.fromisoformat(version["updated_at"]) < pushed
    }
    used = with_listed(package, staying.keys() - old, known)
    known |= read_manifests(package, old - used - known.keys())
    # A signature or attestation names what it's about as its subject, and no list
    # names it. A manifest with neither layers nor a list is of an unknown kind.
    while more := {
        digest
        for digest in old - used
        if known[digest].get("subject", {}).get("digest") in used
        or not {"layers", "manifests"} & known[digest].keys()
    }:
        used |= with_listed(package, more, known)
    found = old - used
    freed = blobs(with_listed(package, found, known), known)
    size = sum(freed[blob] for blob in freed.keys() - blobs(used, known).keys())
    sys.stdout.write(f"{package}: {len(found)} leftover versions with {size} bytes\n")
    # A run that's cut off then leaves no list that names a missing manifest.
    oldest = sorted(found, key=lambda d: (listed[d]["created_at"], d))
    order = TopologicalSorter(dict.fromkeys(oldest, ()))
    for digest in oldest:
        # In the manifest's order, so that a dry run names what a real run takes.
        for child in children(known[digest]):
            if child in found:
                order.add(child, digest)
    return list(order.static_order())


def prune(
    package: str,
    tagged: dict[str, str],
    faults: list[str],
    min_age: timedelta = timedelta(),
    *,
    dry_run: bool,
) -> set[str]:
    """Delete a package's stale and excess versions, and return the tags left."""
    path = f"{PACKAGES}/{package}/versions"
    newest = set(list(tagged)[:10])
    now = datetime.now(UTC)
    listed, count = list_versions(package)
    staying = {}
    stale = []
    for digest, version in listed.items():
        names = set(tags_of(version))
        created = datetime.fromisoformat(version["created_at"])
        # This may not move when a re-run uploads the same content again. In the
        # image packages, it always equals created_at.
        updated = datetime.fromisoformat(version["updated_at"])
        if (
            bool(names)
            and all(RELEASE.fullmatch(name) for name in names)
            and not names & newest
            and (not names & tagged.keys() or created < now - min_age)
            and (names <= tagged.keys() or updated < now - UNTAGGED_AGE)
        ):
            stale.append(digest)
        else:
            staying[digest] = version
    kept = set()
    doomed = []  # What to delete, and why. It stays empty after a fault.
    if len(listed) < count:
        kept |= tagged.keys()  # Any of them may have a version left.
        faults.append(f"{package}: GitHub listed {len(listed)} of {count} versions")
    else:
        try:
            known: Manifests = {}
            over = over_ceiling(package, staying, tagged, known)
            sweeps = package == "afakt-server"
            leftovers = []
            if sweeps or dry_run:
                stays = {d: v for d, v in staying.items() if d not in over}
                leftovers = find_leftovers(package, listed, stays, known)
            # Only now, after every read, may anything go.
            doomed = [(digest, []) for digest in stale]
            doomed += [(digest, ["over the ceiling"]) for digest in reversed(over)]
            if sweeps:
                taken = leftovers[:MAX_LEFTOVERS]
                waiting = leftovers[MAX_LEFTOVERS:]
                doomed += [
                    (d, [f"leftover {d} of {listed[d]['created_at']}"]) for d in taken
                ]
                sys.stdout.write(
                    f"{package}: this run takes {len(taken)} leftovers, "
                    f"and {len(waiting)} wait\n"
                )
                for digest in waiting if dry_run else []:
                    created = listed[digest]["created_at"]
                    sys.stdout.write(f"waits: {digest} of {created}\n")
        except (subprocess.CalledProcessError, ValueError) as error:
            faults.append(f"{package}: {error}")
    for digest, why in doomed:
        version = listed[digest]
        note = " ".join([*sorted(tags_of(version)), *why])
        try:
            delete(f"{path}/{version['id']}", note, dry_run=dry_run)
        except subprocess.CalledProcessError as error:
            # It may be a list that stays, so nothing after it goes.
            faults.append(f"{package}: {error}")
            break
        del listed[digest]
    return kept.union(*map(tags_of, listed.values()))


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true", help="delete nothing")
    dry_run = parser.parse_args().dry_run

    tagged = releases()
    faults: list[str] = []
    for package in ("afakt", "afakt-workload", "afakt-guest-init"):
        prune(package, tagged, faults, dry_run=dry_run)

    # A release keeps its Git tag for as long as it keeps its bundle or its
    # server's image. Without the tag, either would look like a canceled release's.
    kept = prune("afakt-server", tagged, faults, SERVER_AGE, dry_run=dry_run)
    kept |= prune("afakt-bundle", tagged, faults, BUNDLE_AGE, dry_run=dry_run)
    for image, tag in list(tagged.items())[10:]:
        if image not in kept:
            ref = f"repos/tbhb-dev/afakt/git/refs/tags/{tag}"
            delete(ref, tag, dry_run=dry_run)
    if faults:
        msg = "Pruning these packages failed:\n" + "\n".join(faults)
        raise SystemExit(msg)


if __name__ == "__main__":
    main()
