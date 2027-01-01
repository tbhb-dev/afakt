# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Run ci.yml's choice of runs to cancel against answers of the GitHub API."""

import json
import os
import subprocess
from pathlib import Path
from typing import Any

import pytest
import yaml

JOB = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"][
    "cancel-dropped"
]
(STEP,) = JOB["steps"]

# Answers each request from a file, and records the cancellations.
GH = """#!/usr/bin/env bash
set -eu
for arg; do
  case $arg in
  */cancel) echo "$arg" >>"$FAKE/cancelled"
    [[ ! -e $FAKE/refusal ]] || { cat "$FAKE/refusal" >&2; exit 1; }
    exit ;;
  */actions/runs\\?*) exec cat "$FAKE/runs" ;;
  sha=*) exec cat "$FAKE/${arg#sha=}" ;;
  esac
done
exit 2
"""


def answer(group: str | None, main: str) -> dict[str, Any]:
    """Shape the GraphQL answer as GitHub gave it on 2026-12-23."""
    ref = None if group is None else {"target": {"oid": group}}
    compare = {"compare": {"status": main}}
    return {"data": {"repository": {"group": ref, "main": compare}}}


def run(
    number: int, sha: str, status: str = "in_progress", branch: str = ""
) -> dict[str, Any]:
    """Name the fields that the step reads from a listed run."""
    return {
        "id": number,
        "head_sha": sha,
        "status": status,
        "head_branch": branch or f"gh-readonly-queue/main/pr-{number}-base",
    }


def cancel(
    tmp_path: Path,
    runs: list[dict[str, Any]],
    answers: dict[str, dict[str, Any]],
    *,
    refusal: str = "",
) -> tuple[int, list[int]]:
    """Run the step, and return its status and the runs that it cancelled."""
    (tmp_path / "gh").write_text(GH)
    (tmp_path / "gh").chmod(0o755)
    (tmp_path / "runs").write_text(json.dumps({"workflow_runs": runs}))
    for sha, body in answers.items():
        (tmp_path / sha).write_text(json.dumps(body))
    if refusal:
        (tmp_path / "refusal").write_text(refusal)
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "FAKE": str(tmp_path),
        "QUERY": STEP["env"]["QUERY"],
        "GITHUB_REPOSITORY": "tbhb-dev/afakt",
        "GITHUB_RUN_ID": "100",
    }
    done = subprocess.run(
        ["bash", "-e", "-c", STEP["run"]], env=env, check=False, timeout=30
    )
    log = tmp_path / "cancelled"
    calls = log.read_text().split() if log.exists() else []
    return done.returncode, [int(call.split("/")[-2]) for call in calls]


@pytest.mark.parametrize(
    ("group", "main", "cancelled"),
    [
        (None, "DIVERGED", True),
        (None, "AHEAD", True),
        # The branch holds another group of the same name.
        ("newer", "DIVERGED", True),
        # A live group.
        ("sha", "AHEAD", False),
        ("sha", "DIVERGED", False),
        # A merged group, before and after GitHub deletes its branch.
        ("sha", "IDENTICAL", False),
        (None, "IDENTICAL", False),
        (None, "BEHIND", False),
    ],
)
def test_choice(tmp_path: Path, group: str | None, main: str, cancelled: bool) -> None:
    status, ids = cancel(tmp_path, [run(1, "sha")], {"sha": answer(group, main)})
    assert (status, ids) == (0, [1] if cancelled else [])


def test_only_older_unfinished_queue_runs_are_checked(tmp_path: Path) -> None:
    runs = [
        run(101, "newer"),
        run(100, "self"),
        run(4, "done", status="completed"),
        run(3, "other", branch="gh-readonly-queue/release/pr-3-base"),
        run(2, "gone", status="queued"),
        run(1, "gone", status="waiting"),
    ]
    # The fake fails for a commit without an answer, so only `gone` is asked.
    assert cancel(tmp_path, runs, {"gone": answer(None, "DIVERGED")}) == (0, [2, 1])


def test_no_runs(tmp_path: Path) -> None:
    assert cancel(tmp_path, [], {}) == (0, [])


def test_a_failed_check_keeps_the_run_and_goes_on(tmp_path: Path) -> None:
    runs = [run(2, "unknown"), run(1, "gone")]
    assert cancel(tmp_path, runs, {"gone": answer(None, "DIVERGED")}) == (1, [1])


def test_an_answer_without_a_comparison_keeps_the_run(tmp_path: Path) -> None:
    body = {"data": {"repository": {"group": None, "main": {"compare": None}}}}
    assert cancel(tmp_path, [run(1, "sha")], {"sha": body}) == (0, [])


@pytest.mark.parametrize(
    ("refusal", "status"),
    [
        ("gh: Cannot cancel a workflow run that is completed. (HTTP 409)", 0),
        (
            (
                '{"message":"Cannot cancel a workflow run that is not in progress.",'
                '"status":"409"}'
                "gh: Cannot cancel a workflow run that is not in progress. (HTTP 409)"
            ),
            0,
        ),
        ("gh: Cannot cancel a workflow run that is not in progress. (HTTP 403)", 1),
        ("gh: Another conflict (HTTP 409)", 1),
        ("gh: Resource not accessible by integration (HTTP 403)", 1),
    ],
)
def test_a_refused_cancellation_goes_on(
    tmp_path: Path, refusal: str, status: int
) -> None:
    runs = [run(2, "gone"), run(1, "gone")]
    answers = {"gone": answer(None, "DIVERGED")}
    assert cancel(tmp_path, runs, answers, refusal=refusal) == (status, [2, 1])


def test_only_this_job_can_cancel_and_nothing_waits_for_it() -> None:
    workflow = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())
    assert "actions" not in workflow["permissions"]
    writers = [
        name
        for name, job in workflow["jobs"].items()
        if job.get("permissions", {}).get("actions") == "write"
    ]
    # The other one runs main's action that deletes caches.
    assert sorted(writers) == ["cancel-dropped", "delete-replaced-caches"]
    assert "cancel-dropped" not in workflow["jobs"]["conclusion"]["needs"]
    assert JOB["if"] == "github.event_name == 'merge_group'"
    assert "needs" not in JOB
    assert "uses" not in STEP
