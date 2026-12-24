#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Delete development images 30 days after their last publication.

An image that main ever pinned in an images.txt stays for good, because an
installed afakt can still boot it.
"""

import argparse
import json
import re
from datetime import UTC, datetime, timedelta
from typing import Any

from prune import RELEASE, output

PINS = ":(glob)**/images.txt"
MAX_AGE = timedelta(days=30)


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


def expired(versions: list[dict[str, Any]], pins: set[str], now: datetime) -> list[int]:
    stale = []
    for version in versions:
        tags = version["metadata"]["container"]["tags"]
        # Publishing the same bytes again only moves updated_at.
        updated = datetime.fromisoformat(version["updated_at"])
        # Untagged platform manifests and indexes with other tags may still be in use.
        if (
            tags
            and all(RELEASE.fullmatch(tag) for tag in tags)
            and updated < now - MAX_AGE
            and version["name"] not in pins
        ):
            stale.append(version["id"])
    return stale


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "image",
        choices=(
            "base-alpine",
            "base-ubuntu",
            "vm-base-arm64",
            "vm-base-amd64",
            "vm-base-hyperv-amd64",
        ),
    )
    image = parser.parse_args().image
    pins = pinned()
    path = f"/orgs/tbhb-dev/packages/container/afakt-{image}/versions"
    listing = output("gh", "api", "--paginate", "--slurp", f"{path}?per_page=100")
    versions = [version for page in json.loads(listing) for version in page]
    for identifier in expired(versions, pins, datetime.now(UTC)):
        output("gh", "api", "-X", "DELETE", f"{path}/{identifier}")


if __name__ == "__main__":
    main()
