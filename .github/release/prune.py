#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Expire development releases in main commit-count order."""

import json
import re
import subprocess


def output(*args: str) -> str:
    return subprocess.check_output(args, text=True)  # noqa: S603 - fixed executables and validated tags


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
        path = f"/orgs/tbhb-dev/packages/container/{package}/versions"
        pages = json.loads(output("gh", "api", "--paginate", "--slurp", path))
        for page in pages:
            for version in page:
                names = set(version["metadata"]["container"]["tags"])
                if names and names <= expired.keys():
                    output("gh", "api", "-X", "DELETE", f"{path}/{version['id']}")

    for tag in expired.values():
        output("gh", "api", "-X", "DELETE", f"repos/tbhb-dev/afakt/git/refs/tags/{tag}")


if __name__ == "__main__":
    main()
