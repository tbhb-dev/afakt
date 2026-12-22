#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Expire development releases in main commit-count order."""

import json
import re
import subprocess
from datetime import UTC, datetime, timedelta

PACKAGES = "/orgs/tbhb-dev/packages/container"
# A host can be locked to a version, so its bundle outlasts the other packages.
BUNDLE_AGE = timedelta(days=14)


def output(*args: str) -> str:
    return subprocess.check_output(args, text=True)  # noqa: S603 - fixed executables and validated tags


def versions(path: str) -> list[dict]:
    pages = json.loads(output("gh", "api", "--paginate", "--slurp", path))
    return [version for page in pages for version in page]


def prune_bundles(expired: dict[str, str]) -> set[str]:
    """Delete old bundles of expired releases and return the tags that remain."""
    path = f"{PACKAGES}/afakt-bundle/versions"
    cutoff = datetime.now(UTC) - BUNDLE_AGE
    kept = set()
    for version in versions(path):
        names = set(version["metadata"]["container"]["tags"])
        created = datetime.fromisoformat(version["created_at"])
        if names and names <= expired.keys() and created < cutoff:
            output("gh", "api", "-X", "DELETE", f"{path}/{version['id']}")
        else:
            kept |= names
    return kept


def main() -> None:
    pattern = re.compile(r"v\d+\.\d+\.0-dev\.(\d+)\+[0-9a-f]{7,40}")
    tags = output("git", "tag", "--merged", "HEAD").splitlines()
    releases = sorted(
        ((int(m[1]), tag) for tag in tags if (m := pattern.fullmatch(tag))),
        reverse=True,
    )
    expired = {tag.replace("+", "_"): tag for _, tag in releases[10:]}
    if not expired:
        return

    for package in ("afakt", "afakt-workload", "afakt-guest-init", "afakt-server"):
        path = f"{PACKAGES}/{package}/versions"
        for version in versions(path):
            names = set(version["metadata"]["container"]["tags"])
            if names and names <= expired.keys():
                output("gh", "api", "-X", "DELETE", f"{path}/{version['id']}")

    # A release keeps its Git tag for as long as it keeps its bundle.
    kept = prune_bundles(expired)
    for image, tag in expired.items():
        if image not in kept:
            ref = f"repos/tbhb-dev/afakt/git/refs/tags/{tag}"
            output("gh", "api", "-X", "DELETE", ref)


if __name__ == "__main__":
    main()
