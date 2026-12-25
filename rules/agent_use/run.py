# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words noprops

"""Have agents do a task from documentation, and check their answers."""

import argparse
import json
import os
import re
import secrets
import shutil
import subprocess  # nosec B404
import sys
import threading
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path
from tempfile import TemporaryDirectory
from typing import NamedTuple, TypedDict, cast

CHECKS = ("types", "imports", "raw_values", "use")
VERDICTS = {"PASSED", "FAILED", "FLAKY", "TIMEOUT"}
INCONCLUSIVE = {"FLAKY", "TIMEOUT"}
INCONCLUSIVE_EXIT = 3
# The harnesses whose launch takes `--no-tools`.
HARNESSES = ("claude", "codex")
AT_ONCE = 5
TSX = re.compile(
    r"^ {0,3}(`{3,}|~{3,})[ \t]*tsx[ \t]*\n(.*?)^ {0,3}\1[ \t]*$",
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
    models: Path
    pages: list[Path]
    brief: bool
    check: bool


class Model(TypedDict):
    name: str
    harness: str
    model: str
    effort: str
    stage: int


class Config(TypedDict):
    runs: int
    required: int
    without_props: int
    models: list[Model]


class Launch(NamedTuple):
    folder: str
    model: Model
    brief: str


class Run(TypedDict):
    name: str
    props: bool
    passed: bool | None  # None: a check timed out or was flaky.
    checks: dict[str, str]
    reason: str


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


def tool_env() -> dict[str, str]:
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
            env=tool_env(),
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


def check_answers(
    options: Options, workspace: Path, answers: Path, failures: dict[str, str]
) -> list[Run]:
    names = sorted(path.parent.name for path in answers.glob("*/answer.tsx"))
    if not (names or failures):
        message = f"No answers found in {options.answers}."
        raise ValueError(message)
    labels = {
        name: {
            check: f"//{options.package}:{options.component}_{name}_{check}_test"
            for check in CHECKS
        }
        for name in names
    }
    every = [label for checks in labels.values() for label in checks.values()]
    summaries = test_answers(workspace, every) if every else {}
    runs: list[Run] = []
    print("Answer | Pages | Result | Failed checks")
    for name in sorted([*names, *failures]):
        checks = {
            check: summaries[label][0] for check, label in labels.get(name, {}).items()
        }
        reason = failures.get(name, "")
        props = "noprops" not in name
        passed = not reason and set(checks.values()) <= {"PASSED"}
        verdict = "pass" if passed else "fail"
        if not props:
            verdict = (
                "the task doesn't need the props" if passed else "expected failure"
            )
        if INCONCLUSIVE & set(checks.values()):
            passed, verdict = None, "inconclusive"
        problems = reason or ", ".join(
            check if status == "FAILED" else f"{check} ({status})"
            for check, status in checks.items()
            if status != "PASSED"
        )
        print(f"{name} | {'full' if props else 'no props'} | {verdict} | {problems}")
        runs.append(
            {
                "name": name,
                "props": props,
                "passed": passed,
                "checks": checks,
                "reason": reason,
            }
        )
    for run in runs:
        for check, status in run["checks"].items():
            if status != "PASSED":
                show_logs(run["name"], check, summaries[labels[run["name"]][check]][1])
    return runs


def write_result(answers: Path, result: dict[str, object]) -> None:
    (answers / "result.json").write_text(
        json.dumps(result, indent=2) + "\n", encoding="utf-8"
    )


def tbhbdev(workspace: Path, *args: str) -> tuple[int, str]:
    """Run `tbhbdev agent`. Its lines name machines, so callers never print them."""
    result = subprocess.run(  # nosec B603 B607
        ["tbhbdev", "agent", *args],
        cwd=workspace,
        env=tool_env(),
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        text=True,
        errors="replace",
        check=False,
        start_new_session=True,  # Ctrl-C must not cut a launch in half.
    )
    return result.returncode, result.stdout


def launch_runs(
    component: str, workspace: Path, answers: Path, plan: list[Launch]
) -> dict[str, str]:
    """Have an agent answer each launch. Return the replies that can't be saved."""
    suffix = secrets.token_hex(3)
    stop = threading.Event()
    live: set[str] = set()
    failures: dict[str, str] = {}

    def end(agent: str) -> None:
        if tbhbdev(workspace, "clean", "--force", agent)[0]:
            print(f"Agent use: couldn't clean up {agent}", file=sys.stderr)
        live.discard(agent)

    def call(run: Launch, *args: str) -> str:
        code, output = tbhbdev(workspace, *args)
        if code:
            stop.set()  # Before this thread can take the next run.
            message = f"{run.folder}: {args[0]} exited {code}"
            raise ValueError(message)
        return output

    def exercise(run: Launch) -> None:
        if stop.is_set():
            return
        agent = f"agent-use-{component}-{run.folder}-{suffix}"
        live.add(agent)
        call(
            run,
            *("launch", "--profile", "scratch", "--no-tools"),
            *("--harness", run.model["harness"], "--model", run.model["model"]),
            *("--effort", run.model["effort"], "--timeout", "600"),
            *("--reason", f"agent use test {component}"),
            *(agent, str(answers / run.brief)),
        )
        if stop.is_set():
            return
        call(run, "wait", agent)
        blocks = TSX.findall(call(run, "log", agent))
        if len(blocks) == 1:
            folder = answers / run.folder
            folder.mkdir()
            (folder / "answer.tsx").write_text(blocks[0][1], encoding="utf-8")
        else:
            failures[run.folder] = "no single tsx block"
        end(agent)

    with ThreadPoolExecutor(AT_ONCE) as pool:
        futures = [pool.submit(exercise, run) for run in plan]
        try:
            for future in as_completed(futures):
                future.result()
        except BaseException:
            stop.set()
            # Killing ends the waits. A launch that's under way ends by itself,
            # and only then can its run be killed.
            for agent in live.copy():
                tbhbdev(workspace, "kill", agent)
            pool.shutdown()
            for agent in live.copy():
                tbhbdev(workspace, "kill", agent)
                end(agent)
            raise
    return failures


def run_agents(options: Options, workspace: Path, answers: Path) -> int:
    config = cast("Config", json.loads(options.models.read_text(encoding="utf-8")))
    plan: list[Launch] = []
    full: dict[str, list[str]] = {}
    skipped: dict[str, str] = {}
    unsupported = False
    for model in config["models"]:
        name = model["name"]
        if model["stage"] != 1:
            skipped[name] = f"stage {model['stage']}"
        elif model["harness"] not in HARNESSES:
            skipped[name] = f"no tool-free launch for {model['harness']} yet"
            unsupported = True
        else:
            full[name] = [f"{name}-{n + 1}" for n in range(config["runs"])]
            plan += [Launch(folder, model, "brief.md") for folder in full[name]]
            plan += [
                Launch(f"{name}-noprops-{n + 1}", model, "brief-noprops.md")
                for n in range(config["without_props"])
            ]
    answers.mkdir(parents=True, exist_ok=True)
    shutil.rmtree(answers)
    write_briefs(options, answers)
    failures = launch_runs(options.component, workspace, answers, plan)
    runs = check_answers(options, workspace, answers, failures)
    write_result(
        answers,
        {
            "component": options.component,
            "runs": runs,
            "skipped": [{"model": m, "reason": why} for m, why in skipped.items()],
        },
    )
    passed = {run["name"]: run["passed"] for run in runs}
    failed = any(run["passed"] for run in runs if not run["props"])
    print("\nModel | Passed | Result")
    for name, folders in full.items():
        results = [passed[folder] for folder in folders]
        passes = results.count(True)
        verdict = "pass"
        if passes < config["required"]:
            verdict = "inconclusive"
            if passes + results.count(None) < config["required"]:
                verdict, failed = "fail", True
        print(f"{name} | {passes} of {len(folders)} | {verdict}")
    for name, why in skipped.items():
        print(f"{name} | | not run: {why}")
    if skipped:
        count = f"{len(skipped)} of {len(config['models'])}"
        print(f"Not a full pass: {count} models didn't run.")
    if failed:
        return 1
    return INCONCLUSIVE_EXIT if None in passed.values() else int(unsupported)


def check_saved(options: Options, workspace: Path, answers: Path) -> int:
    runs = check_answers(options, workspace, answers, {})
    write_result(answers, {"component": options.component, "runs": runs})
    if any(run["passed"] not in (run["props"], None) for run in runs):
        return 1
    return INCONCLUSIVE_EXIT if any(run["passed"] is None for run in runs) else 0


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("component")
    parser.add_argument("package")
    for path in ("answers", "instructions", "task", "models"):
        parser.add_argument(path, type=Path)
    parser.add_argument("pages", nargs="+", type=Path)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--brief", action="store_true", help="write both briefs")
    modes.add_argument("--check", action="store_true", help="check saved answers")
    options = parser.parse_args(argv, namespace=Options())
    try:
        workspace = Path(os.environ["BUILD_WORKSPACE_DIRECTORY"])
        answers = workspace / options.answers
        if options.brief:
            write_briefs(options, answers)
            return 0
        if options.check:
            return check_saved(options, workspace, answers)
        return run_agents(options, workspace, answers)
    except KeyboardInterrupt:
        print("Agent use: interrupted", file=sys.stderr)
    except (OSError, KeyError, ValueError) as error:
        print(f"Agent use: {error}", file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
