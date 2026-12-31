# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""The services of systemd and launchd start the programs alike, with their flags."""

import configparser
import plistlib
import shlex
import subprocess
from pathlib import Path

import pytest

HERE = Path(__file__).parent
# Only a Mac has a keychain that the worker must not ask for.
MAC_ONLY = "--key-in-file"
LINUX = "%h/.local/share/afaktup-next/current/"
MACOS = "__HOME__/Library/Application Support/dev.afaktup-next/current/"


def unit(role: str) -> dict[str, str]:
    """Return the [Service] section of the systemd unit of a program."""
    parser = configparser.ConfigParser(interpolation=None)
    parser.optionxform = str
    path = HERE / f"afakt-{role}-next.service"
    parser.read_string(path.read_text(encoding="utf-8"))
    return dict(parser["Service"])


def agent(role: str) -> dict[str, object]:
    """Parse the LaunchAgent of a program."""
    return plistlib.loads((HERE / f"dev.afakt.{role}-next.plist").read_bytes())


@pytest.mark.parametrize("role", ["server", "worker"])
def test_both_systems_start_the_program_alike(role: str) -> None:
    program = f"afakt-{role}-next"
    linux = shlex.split(unit(role)["ExecStart"])
    macos = [a for a in agent(role)["ProgramArguments"] if a != MAC_ONLY]

    assert linux[0] == LINUX + program
    assert macos[0] == MACOS + program
    assert macos[1:] == [a.replace("%h", "__HOME__") for a in linux[1:]]


@pytest.mark.parametrize("role", ["server", "worker"])
def test_the_program_has_each_flag(role: str) -> None:
    for args in (
        shlex.split(unit(role)["ExecStart"]),
        agent(role)["ProgramArguments"],
    ):
        # With --help, the program reads its flags and starts nothing.
        ran = subprocess.run(
            [f"afakt-{role}-next", *args[1:], "--help"],
            capture_output=True,
            text=True,
            check=False,
        )

        assert ran.returncode == 0, f"afakt-{role}-next refuses: {ran.stderr}"


def test_a_restart_of_the_worker_leaves_its_supervisors() -> None:
    assert unit("worker").get("KillMode") == "process", (
        "afakt-worker-next.service needs KillMode=process: without it, systemd ends "
        "the supervisors of all workloads with the worker"
    )
