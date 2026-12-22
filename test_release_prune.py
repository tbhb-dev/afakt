# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard how long bundles and the Git tags of their releases live."""

import json
import runpy
import subprocess
import sys
from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(".github/release").resolve()))

import prune  # noqa: F401  # coverage measures the module by this name


def release(count: int) -> str:
    return f"v0.1.0-dev.{count}_abcdef0"


def version(count: int, days: int, *extra: str) -> dict:
    created = datetime.now(UTC) - timedelta(days=days)
    return {
        "id": count,
        "created_at": created.strftime("%Y-%m-%dT%H:%M:%SZ"),
        "metadata": {"container": {"tags": [release(count), *extra]}},
    }


@pytest.mark.parametrize("releases", [10, 15])
def test_bundles_and_their_tags_stay_for_14_days(
    releases: int, monkeypatch: pytest.MonkeyPatch
) -> None:
    # Release 1 is expired, 2 has another tag, 3 has no bundle, and 15 is old
    # but one of the newest ten.
    bundles = [version(1, 15), version(2, 15, "keep"), version(15, 30)]
    bundles += [version(count, 13) for count in range(4, 15)]
    deleted = []

    def github(args: tuple[str, ...], **_: object) -> str:
        if args[0] == "git":
            count = range(1, releases + 1)
            return "\n".join(release(c).replace("_", "+") for c in count)
        if "DELETE" in args:
            deleted.append(args[-1])
            return ""
        other = [version(count, 1) for count in range(1, 16)]
        return json.dumps([bundles if "/afakt-bundle/" in args[-1] else other])

    monkeypatch.setattr(subprocess, "check_output", github)
    runpy.run_path(".github/release/prune.py", run_name="__main__")
    old = [1, 2, 3, 4, 5] if releases > 10 else []
    # The other packages still keep ten versions, whatever their age.
    base = "/orgs/tbhb-dev/packages/container"
    others = ("afakt", "afakt-workload", "afakt-guest-init", "afakt-server")
    expected = [f"{base}/{name}/versions/{count}" for name in others for count in old]
    if old:
        tags = "repos/tbhb-dev/afakt/git/refs/tags"
        expected.append(f"{base}/afakt-bundle/versions/1")
        expected += [f"{tags}/v0.1.0-dev.{count}+abcdef0" for count in (3, 1)]
    assert deleted == expected
