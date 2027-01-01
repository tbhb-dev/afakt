# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the test time budget in the binary matrix."""

import re
import shlex
from pathlib import Path
from typing import Any, NamedTuple

import pytest
import yaml


def binary() -> dict[str, Any]:
    return yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"][
        "binary"
    ]


def test_windows_workspace_status_override() -> None:
    """Windows sets the empty command after the workspace's build options."""
    job = binary()
    setup = next(step for step in job["steps"] if step["name"] == "Set up Bazel")
    assert (
        "${{ runner.os == 'Windows' && 'build --workspace_status_command=' || '' }}"
        in setup["with"]["bazelrc"]
    )
    assert "build:windows --workspace_status_command=" not in setup["with"]["bazelrc"]


class GuardedStep(NamedTuple):
    name: str
    guarded: str
    target: str
    dump_interval: int
    minutes: int
    limit: int


@pytest.mark.parametrize(
    "spec",
    [
        GuardedStep(
            "Test afakt",
            "runner.os == 'macOS' || runner.os == 'Windows'",
            "//test/e2e/afakt:afakt_test",
            5,
            25,
            52,
        ),
        GuardedStep(
            "Build, sign and verify afakt",
            "runner.os == 'Windows'",
            "//ci/release:signature_test",
            2,
            4,
            10,
        ),
    ],
)
def test_binary_watchdog(spec: GuardedStep) -> None:
    """Each guarded step retries within its time budget."""
    job = binary()
    for os in ("macos-latest", "windows-latest"):
        assert f'"{os}"' in job["strategy"]["matrix"]["os"]
    steps = {step["if"]: step for step in job["steps"] if step["name"] == spec.name}
    step = steps[spec.guarded]
    assert step["shell"] == "pwsh"
    args = shlex.split(step["run"])
    assert args[0] == "ci/run/hang-watchdog.ps1"
    assert "-noretry" not in step["run"].lower()
    assert "--experimental_enable_thread_dump" in args
    assert f"--experimental_thread_dump_interval={spec.dump_interval}m" in args
    assert spec.target in args
    assert "--flaky_test_attempts=1" in args
    linux, others = re.fullmatch(
        r"\$\{\{ matrix\.os == 'ubuntu-26\.04' && (\d+) \|\| (\d+) \}\}",
        job["timeout-minutes"],
    ).groups()
    assert int(linux) == 30
    minutes = int(args[args.index("-Minutes") + 1])
    limit = step["timeout-minutes"]
    assert minutes == spec.minutes
    assert limit == spec.limit
    assert minutes > spec.dump_interval
    assert 2 * minutes < limit < int(others)


def test_test_afakt_gets_25_minutes_per_attempt() -> None:
    """Test afakt gets 25 minutes per attempt even when a disk cache exists."""
    steps = binary()["steps"]
    [step] = [
        s
        for s in steps
        if s["name"] == "Test afakt" and "hang-watchdog" in s.get("run", "")
    ]
    args = shlex.split(step["run"])
    assert args[args.index("-Minutes") + 1] == "25"
    assert step["timeout-minutes"] == 52
