# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the Bazel test time budget in the binary matrix."""

import shlex
from pathlib import Path

import pytest
import yaml


def test_windows_workspace_status_override() -> None:
    """Windows sets the empty command after the workspace's build options."""
    job = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"]["binary"]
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
            "//cmd/afakt:afakt_test",
            5,
        ),
        (
            "Build, sign and verify afakt",
            "runner.os == 'Windows'",
            "//:signature_test",
            2,
        ),
    ],
)
def test_binary_watchdog(
    name: str, guarded: str, target: str, dump_interval: int
) -> None:
    """Each guarded Windows step retries within its existing time budget."""
    job = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"]["binary"]
    runners = job["strategy"]["matrix"]["os"]
    assert all(name in runners for name in ("macos-latest", "windows-latest"))
    steps = {step["if"]: step for step in job["steps"] if step["name"] == name}
    step = steps[guarded]
    assert step["shell"] == "pwsh"
    args = shlex.split(step["run"])
    assert args[0] == ".github/hang-watchdog.ps1"
    assert "-noretry" not in step["run"].lower()
    assert "--experimental_enable_thread_dump" in args
    assert f"--experimental_thread_dump_interval={dump_interval}m" in args
    assert target in args
    minutes = int(args[args.index("-Minutes") + 1])
    assert minutes > dump_interval
    assert 2 * minutes < step["timeout-minutes"] < job["timeout-minutes"]
