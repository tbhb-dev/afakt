# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the Bazel warm-ups and test time budget in the binary matrix."""

import re
import shlex
from itertools import pairwise
from pathlib import Path

import pytest
import yaml

# An expression that gives one system its own words.
BY_SYSTEM = re.compile(r"\$\{\{ runner\.os == '(\w+)' && '([^']*)' \|\| '([^']*)' \}\}")
# A Bazel command, by itself or under the hang watchdog.
COMMAND = re.compile(
    r"(?:\bbazel|\s--)\s+(--output_base=\S+ )?(aquery|build|test)\s(.*)"
)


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
            "//test/e2e/afakt:afakt_test",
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
    for os in ("macos-latest", "windows-latest"):
        assert f'"{os}"' in job["strategy"]["matrix"]["os"]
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


def words(step: dict[str, str], system: str) -> str:
    run = step.get("run", "").replace("\\\n", " ")
    return BY_SYSTEM.sub(lambda m: m[2] if m[1] == system else m[3], run)


def shell(step: dict[str, str], system: str) -> str:
    return step.get("shell", "pwsh" if system == "Windows" else "bash")


def runs_on(step: dict[str, str], system: str) -> bool:
    terms = step.get("if", "").split("||")
    found = [re.match(r"\s*runner\.os (==|!=) '(\w+)'", term) for term in terms]
    return any(not m or (m[2] == system) == (m[1] == "==") for m in found)


@pytest.mark.parametrize(("system", "commands"), [("macOS", 4), ("Windows", 3)])
def test_each_command_has_its_own_warm_up(system: str, commands: int) -> None:
    """The step before a build or test loads what it does, within a time limit."""
    job = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"]["binary"]
    # .bazelrc gives these to `test` alone, and `build` needs them spelled out.
    lines = re.findall(r"(?m)^test(|:macos) (--\S+)", Path(".bazelrc").read_text())
    test_only = [option for config, option in lines if not config or system == "macOS"]
    test_only.append("--test_summary=terse")  # test:ci in rules/preset.bazelrc
    steps = [step for step in job["steps"] if runs_on(step, system)]
    checked = 0
    for before, step in pairwise(steps):
        if not (command := COMMAND.search(words(step, system))):
            continue
        startup, verb, args = command.groups()
        if verb == "aquery":
            assert "--nofetch" in shlex.split(args), step["name"]
            continue
        warm_up, *got = shlex.split(words(before, system))
        suffix = "ps1" if shell(step, system) == "pwsh" else "sh"
        assert warm_up == f".github/fetch-retry.{suffix}", step["name"]
        assert shell(before, system) == shell(step, system), step["name"]
        want = shlex.split((startup or "") + args)
        if verb == "test":
            # The CI preset otherwise gives a failed test another attempt.
            assert "--flaky_test_attempts=1" in want, step["name"]
            for option in test_only:
                assert option in got, step["name"]
                got.remove(option)
        assert got == want, step["name"]
        assert before["continue-on-error"] is True
        assert before["timeout-minutes"] < job["timeout-minutes"]
        assert "continue-on-error" not in step, step["name"]
        checked += 1
    assert checked == commands
