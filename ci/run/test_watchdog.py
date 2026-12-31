# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the test time budget in the binary matrix."""

import re
import shlex
from pathlib import Path
from typing import Any

import pytest
import yaml


def binary() -> dict[str, Any]:
    return yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"][
        "binary"
    ]


def restored(value: object, *, cache: bool) -> str:
    """Fill in what depends on a restored disk cache, as GitHub would."""
    output = r"steps\.caches\.outputs\.disk-cache"
    choice = rf"\$\{{\{{ {output} == 'true' && (\d+) \|\| (\d+) \}}\}}"
    return re.sub(choice, lambda found: found[1 if cache else 2], str(value))


def test_windows_workspace_status_override() -> None:
    """Windows sets the empty command after the workspace's build options."""
    job = binary()
    setup = next(step for step in job["steps"] if step["name"] == "Set up Bazel")
    assert (
        "${{ runner.os == 'Windows' && 'build --workspace_status_command=' || '' }}"
        in setup["with"]["bazelrc"]
    )
    assert "build:windows --workspace_status_command=" not in setup["with"]["bazelrc"]


@pytest.mark.parametrize(
    ("name", "guarded", "target", "dump_interval"),
    [
        (
            "Test afakt",
            "runner.os == 'macOS' || runner.os == 'Windows'",
            "//test/e2e/afakt:afakt_test",
            5,
        ),
        (
            "Build, sign and verify afakt",
            "runner.os == 'Windows'",
            "//ci/release:signature_test",
            2,
        ),
    ],
)
def test_binary_watchdog(
    name: str, guarded: str, target: str, dump_interval: int
) -> None:
    """Each guarded step retries within its time budget, with a cache and without."""
    job = binary()
    for os in ("macos-latest", "windows-latest"):
        assert f'"{os}"' in job["strategy"]["matrix"]["os"]
    steps = {step["if"]: step for step in job["steps"] if step["name"] == name}
    step = steps[guarded]
    assert step["shell"] == "pwsh"
    args = shlex.split(restored(step["run"], cache=True))
    assert args[0] == "ci/run/hang-watchdog.ps1"
    assert "-noretry" not in step["run"].lower()
    assert "--experimental_enable_thread_dump" in args
    assert f"--experimental_thread_dump_interval={dump_interval}m" in args
    assert target in args
    assert "--flaky_test_attempts=1" in args
    linux, others = re.fullmatch(
        r"\$\{\{ matrix\.os == 'ubuntu-26\.04' && (\d+) \|\| (\d+) \}\}",
        job["timeout-minutes"],
    ).groups()
    assert int(linux) == 30
    for cache in (True, False):
        filled = shlex.split(restored(step["run"], cache=cache))
        minutes = int(filled[filled.index("-Minutes") + 1])
        limit = int(restored(step["timeout-minutes"], cache=cache))
        assert minutes > dump_interval
        assert 2 * minutes < limit < int(others)


@pytest.mark.parametrize(
    ("cache", "minutes", "limit"), [(True, "10", 22), (False, "25", 52)]
)
def test_only_a_job_without_a_disk_cache_gets_more_time(
    *, cache: bool, minutes: str, limit: int
) -> None:
    steps = binary()["steps"]
    [caches] = [step for step in steps if step.get("id") == "caches"]
    assert caches["uses"] == "./.github/actions/remote-cache"
    [step] = [
        s
        for s in steps
        if s["name"] == "Test afakt" and "hang-watchdog" in s.get("run", "")
    ]
    assert steps.index(caches) < steps.index(step)
    args = shlex.split(restored(step["run"], cache=cache))
    assert args[args.index("-Minutes") + 1] == minutes
    assert int(restored(step["timeout-minutes"], cache=cache)) == limit


def test_the_cache_action_says_whether_it_restored_a_disk_cache() -> None:
    path = Path(".github/actions/remote-cache/action.yml")
    action = yaml.safe_load(path.read_text())
    # A cache from an earlier commit counts, which `cache-hit` leaves out. A
    # restore that was skipped or found nothing has no matched key.
    assert action["outputs"]["disk-cache"]["value"] == (
        "${{ steps.disk.outputs.cache-matched-key != '' }}"
    )
    [disk] = [s for s in action["runs"]["steps"] if s.get("id") == "disk"]
    assert disk["uses"].startswith("actions/cache/restore@")
