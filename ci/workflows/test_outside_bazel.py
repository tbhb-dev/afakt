# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Hold CI's checks to `bazel test` in one job, the rules bazel-010 and bazel-012.

Each `run:` step of each workflow is one `bazel test`, `build` or `fetch`
command, or is in ci/workflows/outside-bazel.yml with its reason. `bazel run` isn't
one of them: it runs a check outside `bazel test`.

Each job that runs `bazel test` is the job `checks` of ci.yml, or is in
ci/workflows/own-jobs.yml with its reason.
"""

import re
from collections import Counter
from pathlib import Path
from typing import Any

import pytest
import yaml

LIST = "ci/workflows/outside-bazel.yml"
JOBS = "ci/workflows/own-jobs.yml"
MAIN_JOB = ("ci.yml", "checks")
# One command alone, maybe under `timeout` or the hang watchdog, which starts
# Bazel itself.
COMMAND = re.compile(
    r"(?:(?:timeout (?:-k \S+ )?\S+ )?bazel "
    # `is_bazel` writes X for a GitHub expression.
    r"|ci/run/hang-watchdog\.ps1 -Minutes (?:\d+|X) -OutDir \S+ -- )"
    r"(?:test|build|fetch) [^;&|<>`]*"
)
TESTS = re.compile(r"\bbazel(?:isk)?\s+test\b|hang-watchdog\.ps1 .*-- test\b")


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


def runs_tests(script: str) -> bool:
    lines = script.replace("\\\n", " ").splitlines()
    return any(TESTS.search(line) for line in lines if line.strip()[:1] != "#")


def job_problems(
    workflows: dict[str, dict[str, Any]], listed: dict[str, dict[str, str]]
) -> list[str]:
    own = {
        (name, job)
        for name, workflow in workflows.items()
        for job, content in workflow["jobs"].items()
        if any(runs_tests(step.get("run", "")) for step in content.get("steps", []))
    } - {MAIN_JOB}
    entries = {
        (name, job): reason
        for name, jobs in listed.items()
        for job, reason in jobs.items()
    }
    found = [
        f".github/workflows/{name}: job {job!r} runs tests beside the job `checks`. "
        f"Leave them there: a slow test is no reason for a job of its own ({JOBS})"
        for name, job in sorted(own - set(entries))
    ]
    for (name, job), reason in sorted(entries.items()):
        if (name, job) not in own:
            found.append(f"{JOBS}: {name}: {job!r} runs no tests. Delete the entry")
        if not reason or not reason.strip() or "\n" in reason.strip():
            found.append(f"{JOBS}: {name}: {job!r} needs a reason of one line")
    return [f"bazel-012: {problem}" for problem in found]


def read_workflows() -> dict[str, dict[str, Any]]:
    paths = Path(".github/workflows").glob("*.y*ml")
    workflows = {path.name: yaml.safe_load(path.read_text()) for path in paths}
    assert workflows
    return workflows


def test_only_listed_steps_run_outside_bazel_test() -> None:
    found = problems(read_workflows(), yaml.safe_load(Path(LIST).read_text()))
    assert not found, "\n".join(found)


def test_only_listed_jobs_run_tests_beside_the_main_job() -> None:
    found = job_problems(read_workflows(), yaml.safe_load(Path(JOBS).read_text()))
    assert not found, "\n".join(found)


@pytest.mark.parametrize(
    ("script", "listed", "message"),
    [
        ("bazel test //a", {}, "beside the job `checks`"),
        ("sudo true\ntimeout 9m bazel \\\n  test //a", {}, "beside the job `checks`"),
        ("test=(bazel test --jobs=1)", {}, "beside the job `checks`"),
        ("x/hang-watchdog.ps1 -Minutes 4 -- test //a", {}, "beside the job `checks`"),
        ("bazel test //a", {"own": " "}, "needs a reason"),
        ("bazel build //a", {"own": "Why."}, "Delete the entry"),
        ("# bazel test //a\nmake", {"own": "Why."}, "Delete the entry"),
        ("bazel test //a", {"own": "Why."}, None),
        ("bazel build //a", {}, None),
    ],
)
def test_a_job_with_tests_is_listed(
    script: str, listed: dict[str, str], message: str | None
) -> None:
    # `checks` needs no entry, but only in ci.yml.
    jobs = {"checks": {"steps": [{"run": "bazel test //..."}]}}
    jobs["own"] = {"steps": [{"uses": "a/b"}, {"run": script}]}
    found = job_problems({"ci.yml": {"jobs": jobs}}, {"ci.yml": listed})
    assert len(found) == (message is not None)
    assert not message or (found[0].startswith("bazel-012: ") and message in found[0])
    other = job_problems({"other.yml": {"jobs": {"checks": jobs["checks"]}}}, {})
    assert len(other) == 1


@pytest.mark.parametrize(
    "script",
    [
        "bazel test --config=ci //...",
        'timeout -k 30s 80m bazel test "$GO_ACTION_ENV" //...',
        "# Why.\nbazel build \\\n  //cmd/afakt-workload\n",
        "ci/run/hang-watchdog.ps1 -Minutes 4 -OutDir d -- test //ci/release:sign_test",
        "ci/run/hang-watchdog.ps1 -Minutes ${{ a && 1 || 2 }} -OutDir d -- test //a",
        "bazel test //a ${{ runner.os == 'Windows' && '//b' || '' }}",
    ],
)
def test_a_bazel_command_passes(script: str) -> None:
    assert is_bazel(script)


@pytest.mark.parametrize(
    "script",
    [
        "bash ci/check.sh",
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
