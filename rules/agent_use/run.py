# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words noprops

"""Assemble documentation briefs and check saved answers."""

import argparse
import json
import os
import re
import subprocess  # nosec B404
import sys
from pathlib import Path
from tempfile import TemporaryDirectory
from typing import TypedDict, cast

CHECKS = ("types", "imports", "raw_values", "use")
VERDICTS = {"PASSED", "FAILED", "FLAKY", "TIMEOUT"}
TSX = re.compile(
    r"^ {0,3}(`{3,}|~{3,})[ \t]*tsx[ \t]*\n.*?^ {0,3}\1[ \t]*$",
    re.MULTILINE | re.DOTALL,
)
PROPS = re.compile(
    r"^##[ \t]+Props[ \t]*\n.*?(?=^#{1,2}[ \t]|\Z)", re.MULTILINE | re.DOTALL
)

type Summaries = dict[str, tuple[str, list[str]]]


class Options(argparse.Namespace):
    component: str
    package: str
    answers: Path
    instructions: Path
    task: Path
    pages: list[Path]
    brief: bool
    check: bool


class Run(TypedDict):
    name: str
    props: bool
    passed: bool
    failed: list[str]


def write_briefs(options: Options, answers: Path) -> None:
    instructions = options.instructions.read_text(encoding="utf-8")
    task = options.task.read_text(encoding="utf-8")
    pages = [page.read_text(encoding="utf-8") for page in options.pages]
    reduced = [PROPS.subn("", TSX.sub("", page)) for page in pages]
    if not any(count for _, count in reduced):
        message = "The documentation has no Props section."
        raise ValueError(message)
    answers.mkdir(parents=True, exist_ok=True)
    for name, docs in (
        ("brief.md", pages),
        ("brief-noprops.md", [page for page, _ in reduced]),
    ):
        brief = "\n\n".join(part.strip() for part in [instructions, *docs, task])
        (answers / name).write_text(brief + "\n", encoding="utf-8")
        print(options.answers / name)


def bazel_env() -> dict[str, str]:
    env = {
        key: value
        for key, value in os.environ.items()
        if not key.startswith("AFAKT_PYTHON_")
        and key
        not in {
            "PYTHONPATH",
            "PYTHONNOUSERSITE",
            "PYTHONDONTWRITEBYTECODE",
            "PYTHONSAFEPATH",
            "UV_PYTHON",
            "UV_PYTHON_DOWNLOADS",
        }
    }
    if "AFAKT_PYTHON_BIN" in os.environ:
        # The launcher prepends its shims and the Python environment's bin.
        env["PATH"] = env["PATH"].split(os.pathsep, 2)[2]
    return env


def read_summaries(events: Path) -> Summaries:
    summaries: Summaries = {}
    with events.open(encoding="utf-8") as stream:
        for line in stream:
            event = cast("dict[str, object]", json.loads(line))
            if "testSummary" in event:
                event_id = cast("dict[str, dict[str, str]]", event["id"])
                summary = cast("dict[str, object]", event["testSummary"])
                logs = cast("list[dict[str, str]]", summary.get("failed", []))
                summaries[event_id["testSummary"]["label"]] = (
                    str(summary.get("overallStatus", "")),
                    [log["uri"] for log in logs],
                )
    return summaries


def test_answers(workspace: Path, labels: list[str]) -> Summaries:
    with TemporaryDirectory() as temp:
        events = Path(temp) / "events.jsonl"
        command = ["bazelisk", "test", "--keep_going"]
        result = subprocess.run(  # nosec B603 B607
            [*command, f"--build_event_json_file={events}", *labels],
            cwd=workspace,
            env=bazel_env(),
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            check=False,
        )
        if result.returncode not in (0, 3):
            message = f"Bazel exited {result.returncode}.\n{result.stdout.rstrip()}"
            raise ValueError(message)
        summaries = read_summaries(events)
    for label in labels:
        if label not in summaries or summaries[label][0] not in VERDICTS:
            message = f"Bazel did not report a verdict for {label}."
            raise ValueError(message)
    return summaries


def show_logs(name: str, check: str, uris: list[str]) -> None:
    for uri in uris:
        print(f"\n{name} / {check}")
        try:
            log = Path.from_uri(uri).read_text(encoding="utf-8", errors="replace")
            print(log, end="")
        except OSError, ValueError:
            print(f"Test log unavailable at {uri}")


def check_answers(options: Options, workspace: Path, answers: Path) -> int:
    names = sorted(path.parent.name for path in answers.glob("*/answer.tsx"))
    if not names:
        message = f"No answers found in {options.answers}."
        raise ValueError(message)
    labels = {
        name: {
            check: f"//{options.package}:{options.component}_{name}_{check}_test"
            for check in CHECKS
        }
        for name in names
    }
    summaries = test_answers(
        workspace, [label for checks in labels.values() for label in checks.values()]
    )
    runs: list[Run] = []
    print("Answer | Pages | Result | Failed checks")
    for name, checks in labels.items():
        failed = [
            check for check, label in checks.items() if summaries[label][0] != "PASSED"
        ]
        props = "noprops" not in name
        passed = not failed
        verdict = "pass" if passed else "fail"
        if not props:
            verdict = (
                "the task doesn't need the props" if passed else "expected failure"
            )
        pages = "full" if props else "no props"
        print(f"{name} | {pages} | {verdict} | {', '.join(failed)}")
        runs.append({"name": name, "props": props, "passed": passed, "failed": failed})
    for run in runs:
        name = run["name"]
        for check in run["failed"]:
            show_logs(name, check, summaries[labels[name][check]][1])
    result = {"component": options.component, "runs": runs}
    (answers / "result.json").write_text(
        json.dumps(result, indent=2) + "\n", encoding="utf-8"
    )
    return int(any(run["props"] != run["passed"] for run in runs))


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("component")
    parser.add_argument("package")
    for path in ("answers", "instructions", "task"):
        parser.add_argument(path, type=Path)
    parser.add_argument("pages", nargs="+", type=Path)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--brief", action="store_true", help="write both briefs")
    modes.add_argument("--check", action="store_true", help="check saved answers")
    options = parser.parse_args(argv, namespace=Options())
    if not (options.brief or options.check):
        print("Use --brief or --check. Model launches come later.")
        return 0
    try:
        workspace = Path(os.environ["BUILD_WORKSPACE_DIRECTORY"])
        answers = workspace / options.answers
        if options.brief:
            write_briefs(options, answers)
            return 0
        return check_answers(options, workspace, answers)
    except (OSError, KeyError, ValueError) as error:
        print(f"Agent use: {error}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
