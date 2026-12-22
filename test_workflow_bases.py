# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the comparison base for each CI event and the boot test's signed image."""

from pathlib import Path

import pytest
import yaml

PR_BASE = "github.event_name == 'pull_request' && format('{0}^1', github.sha)"
QUEUE_BASE = "github.event.merge_group.base_sha"
PUSH_BASE = "github.event.before"


@pytest.mark.parametrize(
    ("job", "step_name", "bases"),
    [
        ("checks", "Check hooks and commit messages", [PR_BASE, QUEUE_BASE, PUSH_BASE]),
        (
            "checks",
            "Run store contracts on Postgres 18",
            [PR_BASE, QUEUE_BASE, PUSH_BASE],
        ),
        (
            "affected-targets",
            "Decide whether the change reaches the binaries",
            [PR_BASE, QUEUE_BASE],
        ),
    ],
)
def test_ci_base(job: str, step_name: str, bases: list[str]) -> None:
    steps = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"][job][
        "steps"
    ]
    checkout = next(
        step for step in steps if step["name"] == "Check out the repository"
    )
    assert checkout["with"]["fetch-depth"] == 0
    step = next(step for step in steps if step["name"] == step_name)
    assert step["env"]["BASE_SHA"] == "${{ " + " || ".join(bases) + " }}"


def test_affected_targets_base() -> None:
    action = yaml.safe_load(
        Path(".github/actions/affected-targets/action.yml").read_text()
    )
    step = next(step for step in action["runs"]["steps"] if step.get("id") == "select")
    assert (
        step["env"]["BASE_SHA"]
        == "${{ " + f"{PR_BASE} || {QUEUE_BASE} || inputs.base" + " }}"
    )
    assert (
        step["env"]["HEAD_SHA"]
        == "${{ github.event.merge_group.head_sha || github.sha }}"
    )


def test_preview_base() -> None:
    steps = yaml.safe_load(Path(".github/workflows/previews-build.yml").read_text())[
        "jobs"
    ]["build"]["steps"]
    checkout = next(
        step for step in steps if step["name"] == "Check out the repository"
    )
    assert checkout["with"]["fetch-depth"] == 0
    step = next(step for step in steps if step.get("id") == "affected")
    assert step["env"]["BASE_SHA"] == "${{ format('{0}^1', github.sha) }}"


def test_vz_inputs_are_signed_for_their_kernel() -> None:
    steps = yaml.safe_load(Path(".github/workflows/vz.yml").read_text())["jobs"][
        "inputs"
    ]["steps"]
    run = next(step for step in steps if step["name"].startswith("Build vm-base"))[
        "run"
    ]
    # The guest kernel panics on an unsigned module, which only a Mac would show.
    key, build, sign = (
        run.index(command)
        for command in (
            "sign-test-vm-base.sh key",
            "with-btf-tools.sh arm64 build //images/vm-base:arm64\n",
            "sign-test-vm-base.sh sign",
        )
    )
    assert key < build < sign
