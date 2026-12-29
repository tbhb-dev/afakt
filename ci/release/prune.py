#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Expire development releases in main commit-count order.

A release that a newer push canceled has packages and no Git tag. Their
versions go once they're a day old. --dry-run prints what would go.

Versions without a registry tag stay, because one can be a platform of a list
that stays, and telling takes a registry read of every list.
"""

import argparse
import json
import re
import subprocess
import sys
from datetime import UTC, datetime, timedelta

PACKAGES = "/orgs/tbhb-dev/packages/container"
# A host can be locked to a version, so its bundle outlasts the other packages.
BUNDLE_AGE = timedelta(days=14)
# A cluster downloads the server's image again when it moves the server to another
# node, or goes back to an older release.
SERVER_AGE = timedelta(days=30)
# A release pushes its Git tag last, so a younger package may still get one.
UNTAGGED_AGE = timedelta(days=1)
# Git tags have a + before the commit and registry tags a _.
RELEASE = re.compile(r"v\d+\.\d+\.0-dev\.(\d+)[+_]([0-9a-f]{7,40})")


def output(*args: str) -> str:
    return subprocess.check_output(args, text=True)  # noqa: S603 - fixed executables and validated tags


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


def prune(
    package: str,
    tagged: dict[str, str],
    min_age: timedelta = timedelta(),
    *,
    dry_run: bool,
) -> set[str]:
    """Delete a package's stale versions and return the tags that remain."""
    path = f"{PACKAGES}/{package}/versions"
    newest = set(list(tagged)[:10])
    now = datetime.now(UTC)
    kept = set()
    for version in versions(path):
        names = set(version["metadata"]["container"]["tags"])
        created = datetime.fromisoformat(version["created_at"])
        # This may not move when a re-run uploads the same content again. In the
        # image packages, it always equals created_at.
        updated = datetime.fromisoformat(version["updated_at"])
        stale = (
            bool(names)
            and all(RELEASE.fullmatch(name) for name in names)
            and not names & newest
            and (not names & tagged.keys() or created < now - min_age)
            and (names <= tagged.keys() or updated < now - UNTAGGED_AGE)
        )
        if stale:
            note = " ".join(sorted(names))
            delete(f"{path}/{version['id']}", note, dry_run=dry_run)
        else:
            kept |= names
    return kept


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dry-run", action="store_true", help="delete nothing")
    dry_run = parser.parse_args().dry_run

    tagged = releases()
    for package in ("afakt", "afakt-workload", "afakt-guest-init"):
        prune(package, tagged, dry_run=dry_run)

    # A release keeps its Git tag for as long as it keeps its bundle or its
    # server's image. Without the tag, either would look like a canceled release's.
    kept = prune("afakt-server", tagged, SERVER_AGE, dry_run=dry_run)
    kept |= prune("afakt-bundle", tagged, BUNDLE_AGE, dry_run=dry_run)
    for image, tag in list(tagged.items())[10:]:
        if image not in kept:
            ref = f"repos/tbhb-dev/afakt/git/refs/tags/{tag}"
            delete(ref, tag, dry_run=dry_run)


if __name__ == "__main__":
    main()
