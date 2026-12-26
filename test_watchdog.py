# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the Bazel test time budget in the binary matrix."""

import re
import shlex
from pathlib import Path

import pytest
import yaml


def _early_exit_block(script: str) -> str:
    start = script.index("if ($client.WaitForExit($Minutes * 60000)) {")
    brace = script.index("{", start)
    depth = 1
    idx = brace
    while depth:
        idx += 1
        depth += (script[idx] == "{") - (script[idx] == "}")
    return script[brace + 1 : idx]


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


def test_watchdog_never_retries_after_exit() -> None:
    """An abrupt server exit returns its exit code without entering a retry."""
    script = Path(".github/hang-watchdog.ps1").read_text()
    block = _early_exit_block(script)
    code = "\n".join(
        line for line in block.splitlines() if not line.lstrip().startswith("#")
    )
    assert re.search(r"^\s*exit \$(?:code|client\.ExitCode)\s*$", code, re.MULTILINE)
    assert not re.search(r"\b(?:continue|break)\b", code)


def test_watchdog_excludes_sensitive_data() -> None:
    """Never collect java.log, heap dumps, core files, or full process lists."""
    script = Path(".github/hang-watchdog.ps1").read_text()
    code = "\n".join(
        line for line in script.splitlines() if not line.lstrip().startswith("#")
    )
    for forbidden in ("java.log", ".hprof", "heapdump", "core."):
        assert forbidden not in code.lower(), forbidden
    ps_calls = re.findall(r"(?<!\$)\bps\s+[^;\n]+", code)
    assert ps_calls
    for call in ps_calls:
        assert "-o rss=" in call
        assert not re.search(r"\b(?:args|command|comm|aux|env)\b|-ef\b|-e\b", call)
