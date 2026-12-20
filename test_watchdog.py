# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the Bazel test time budget in the binary matrix."""

import shlex
from pathlib import Path

import yaml


def test_binary_watchdog() -> None:
    """Both hosted runners need two bounded attempts and time to collect dumps."""
    job = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"]["binary"]
    assert {"macos-latest", "windows-latest"} <= set(job["strategy"]["matrix"]["os"])
    steps = {step["if"]: step for step in job["steps"] if step["name"] == "Test afakt"}
    guarded = "runner.os == 'macOS' || runner.os == 'Windows'"
    assert set(steps) == {"runner.os == 'Linux'", guarded}
    step = steps[guarded]
    assert step["shell"] == "pwsh"
    args = shlex.split(step["run"])
    assert args[0] == ".github/hang-watchdog.ps1"
    assert "-noretry" not in step["run"].lower()
    assert "--experimental_enable_thread_dump" in args
    assert "--experimental_thread_dump_interval=5m" in args
    assert "//cmd/afakt:afakt_test" in args
    minutes = int(args[args.index("-Minutes") + 1])
    assert minutes > 5
    assert 2 * minutes < step["timeout-minutes"] < job["timeout-minutes"]
