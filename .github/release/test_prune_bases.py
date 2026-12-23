# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Exercise workload image retention without registry access."""

import json
import os
import re
import runpy
import sys
lazy from pathlib import Path

import prune_bases
from prune_bases import expired
lazy import pytest


def test_only_old_unshared_indexes_expire() -> None:
    versions = [
        {
            "id": count,
            "name": f"sha256:{count}",
            "metadata": {"container": {"tags": [f"v0.1.0-dev.{count}_abcdef0"]}},
        }
        for count in range(8, 21)
    ]
    versions[0]["metadata"]["container"]["tags"].append("stable")
    versions[1]["metadata"]["container"]["tags"].append("latest")
    versions.append({"id": 21, "name": "", "metadata": {"container": {"tags": []}}})
    assert expired(versions[::-1]) == [10]
    assert not expired(versions[3:])


def test_signatures_outlive_their_image() -> None:
    # ghcr lists a signature as an untagged manifest, found through an index
    # tagged with the signed digest.
    tags = [[f"v0.1.0-dev.{count}_abcdef0"] for count in range(1, 12)]
    tags += [["sha256-" + "0" * 64], []]
    versions = [
        {"id": i, "name": "", "metadata": {"container": {"tags": t}}}
        for i, t in enumerate(tags)
    ]
    assert expired(versions) == [0]


def test_pinned_images_never_expire() -> None:
    pin = re.search(r"sha256:[0-9a-f]{64}", prune_bases.PINS.read_text())
    assert pin
    versions = [
        {
            "id": count,
            "name": f"sha256:{count}",
            "metadata": {"container": {"tags": [f"v0.1.0-dev.{count}_abcdef0"]}},
        }
        for count in range(1, 13)
    ]
    versions[0]["name"] = pin[0]
    assert expired(versions) == [2]


def test_main_lists_pages_and_deletes_expired() -> None:
    for image in ("base-alpine", "vm-base-hyperv-amd64"):
        check_main(image)


def check_main(image: str) -> None:
    path = f"/orgs/tbhb-dev/packages/container/afakt-{image}/versions"
    versions = [
        {
            "id": count,
            "name": f"sha256:{count}",
            "metadata": {"container": {"tags": [f"v0.1.0-dev.{count}_abcdef0"]}},
        }
        for count in range(1, 14)
    ]
    calls = []

    def registry(*args: str) -> str:
        calls.append(args)
        return json.dumps([versions[:6], versions[6:]])

    real_output, real_argv = prune_bases.output, sys.argv
    prune_bases.output, sys.argv = registry, ["prune_bases.py", image]
    try:
        prune_bases.main()
    finally:
        prune_bases.output, sys.argv = real_output, real_argv
    assert calls == [
        ("gh", "api", "--paginate", "--slurp", path),
        *(("gh", "api", "-X", "DELETE", f"{path}/{i}") for i in (1, 2, 3)),
    ]


def test_the_script_runs_main(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    gh = tmp_path / "gh"
    gh.write_text("#!/bin/sh\necho '[]'\n")
    gh.chmod(0o755)
    monkeypatch.setenv("PATH", f"{tmp_path}{os.pathsep}{os.environ['PATH']}")
    real_argv, sys.argv = sys.argv, ["prune_bases.py", "base-alpine"]
    try:
        runpy.run_path(prune_bases.__file__, run_name="__main__")
    finally:
        sys.argv = real_argv
