# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Hold CI's checks to `bazel test`, the rule bazel-010.

Each `run:` step of each workflow is one `bazel test`, `build` or `fetch`
command, or is in .github/outside-bazel.yml with its reason. `bazel run` isn't
one of them: it runs a check outside `bazel test`.
"""

import re
from collections import Counter
from pathlib import Path
from typing import Any

import pytest
import yaml

LIST = ".github/outside-bazel.yml"
# One command alone, maybe under `timeout` or the hang watchdog, which starts
# Bazel itself.
COMMAND = re.compile(
    r"(?:(?:timeout (?:-k \S+ )?\S+ )?bazel (?:--output_base=[^\s;&|<>`]+ )?"
    r"|\.github/hang-watchdog\.ps1 -Minutes \d+ -OutDir \S+ -- )"
    r"(?:test|build|fetch) [^;&|<>`]*"
)


def is_bazel(script: str) -> bool:
    # A GitHub expression is not the shell's, whatever operators it holds.
    script = re.sub(r"\$\{\{.*?\}\}", "X", script).replace("\\\n", " ")
    lines = [line.strip() for line in script.splitlines()]
    commands = [line for line in lines if line and not line.startswith("#")]
    return (
        len(commands) == 1
        and "$(" not in commands[0]
        and COMMAND.fullmatch(commands[0]) is not None
    )


def problems(
    workflows: dict[str, dict[str, Any]], listed: dict[str, dict[str, str]]
) -> list[str]:
    outside = Counter(
        (name, step.get("name", ""))
        for name, workflow in workflows.items()
        for job in workflow["jobs"].values()
        for step in job.get("steps", [])
        if "run" in step and not is_bazel(step["run"])
    )
    entries = {
        (name, step): reason
        for name, steps in listed.items()
        for step, reason in steps.items()
    }
    found = []
    for (name, step), count in sorted(outside.items()):
        where = f".github/workflows/{name}: step {step!r}"
        if not step:
            found.append(f"{where} has no name. Name it, then list it in {LIST}")
        elif (name, step) not in entries:
            found.append(
                f"{where} runs outside `bazel test`. Make it a Bazel test, or list it "
                f"with its reason in {LIST}"
            )
        elif count > 1:
            found.append(f"{where}: {count} steps share one entry. Name each apart")
    for (name, step), reason in sorted(entries.items()):
        if (name, step) not in outside:
            found.append(f"{LIST}: {name}: {step!r} has no such step. Delete the entry")
        if not reason or not reason.strip() or "\n" in reason.strip():
            found.append(f"{LIST}: {name}: {step!r} needs a reason of one line")
    return [f"bazel-010: {problem}" for problem in found]


def test_only_listed_steps_run_outside_bazel_test() -> None:
    paths = Path(".github/workflows").glob("*.y*ml")
    workflows = {path.name: yaml.safe_load(path.read_text()) for path in paths}
    assert workflows
    found = problems(workflows, yaml.safe_load(Path(LIST).read_text()))
    assert not found, "\n".join(found)


@pytest.mark.parametrize(
    "script",
    [
        "bazel test --config=ci //...",
        'timeout -k 30s 80m bazel test "$GO_ACTION_ENV" //...',
        "# Why.\nbazel build \\\n  //cmd/afakt-workload\n",
        'bazel --output_base="$RUNNER_TEMP/second" build //cmd/afakt-workload:signed',
        ".github/hang-watchdog.ps1 -Minutes 4 -OutDir d -- test //:signature_test",
        "bazel test //a ${{ runner.os == 'Windows' && '//b' || '' }}",
    ],
)
def test_a_bazel_command_passes(script: str) -> None:
    assert is_bazel(script)


@pytest.mark.parametrize(
    "script",
    [
        "bash .github/check.sh",
        "bazel run //:gazelle_go -- -mode=diff",
        "bazel test //a && ./check.sh",
        "bazel test //a\n./check.sh",
        "bazel test $(./targets.sh)",
        "",
    ],
)
def test_anything_else_is_caught(script: str) -> None:
    assert not is_bazel(script)


@pytest.mark.parametrize(
    ("steps", "listed", "message"),
    [
        ([{"name": "a", "run": "make"}], {}, "runs outside `bazel test`"),
        ([{"run": "make"}], {}, "has no name"),
        ([{"name": "a", "run": "make"}] * 2, {"a": "Why."}, "share one entry"),
        ([], {"a": "Why."}, "Delete the entry"),
        ([{"name": "a", "run": "bazel test //a"}], {"a": "Why."}, "Delete the entry"),
        ([{"name": "a", "run": "make"}], {"a": ""}, "needs a reason"),
        ([{"name": "a", "run": "make"}], {"a": "   "}, "needs a reason"),
        ([{"name": "a", "run": "make"}], {"a": "One.\nTwo."}, "needs a reason"),
    ],
)
def test_a_wrong_workflow_or_list_is_reported(
    steps: list[dict[str, str]], listed: dict[str, str], message: str
) -> None:
    workflows = {"ci.yml": {"jobs": {"job": {"steps": steps}}}}
    (found,) = problems(workflows, {"ci.yml": listed})
    assert found.startswith("bazel-010: ")
    assert message in found
    assert LIST in found or "share one entry" in found
