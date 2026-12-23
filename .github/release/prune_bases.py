#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Keep ten development versions per workload base, ordered by main commit count."""

import argparse
import json
import re
from pathlib import Path
from typing import Any

from prune import output

# The Linux boot test boots these by digest, however old they get.
PINS = (
    Path(__file__).parents[2]
    / "internal/adapter/outbound/cloudhypervisor/boottest/images.txt"
)


def expired(versions: list[dict[str, Any]]) -> list[int]:
    pattern = re.compile(r"v\d+\.\d+\.0-dev\.(\d+)_[0-9a-f]{7,40}")
    builds = {}
    for version in versions:
        tags = version["metadata"]["container"]["tags"]
        for tag in tags:
            if match := pattern.fullmatch(tag):
                builds[tag] = int(match[1])
    old = set(sorted(builds, key=builds.get, reverse=True)[10:])
    pinned = set(re.findall(r"sha256:[0-9a-f]{64}", PINS.read_text()))
    stale = []
    for version in versions:
        tags = set(version["metadata"]["container"]["tags"])
        # Untagged platform manifests and indexes with other tags may still be in use.
        if tags and tags <= old and version["name"] not in pinned:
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
    path = f"/orgs/tbhb-dev/packages/container/afakt-{image}/versions"
    pages = json.loads(output("gh", "api", "--paginate", "--slurp", path))
    for identifier in expired([version for page in pages for version in page]):
        output("gh", "api", "-X", "DELETE", f"{path}/{identifier}")


if __name__ == "__main__":
    main()
