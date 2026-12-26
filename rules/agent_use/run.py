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
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from dataclasses import dataclass, field
from pathlib import Path
from tempfile import TemporaryDirectory
from typing import TypedDict, cast

import recovery

CHECKS = ("types", "imports", "raw_values", "use")
VERDICTS = {"PASSED", "FAILED", "FLAKY", "TIMEOUT"}
INCONCLUSIVE = {"FLAKY", "TIMEOUT"}
INCONCLUSIVE_EXIT = 3
# The harnesses whose launch takes `--no-tools`.
HARNESSES = ("claude", "codex")
AT_ONCE = 5
# By whether the pages were full, then by whether the answer passed.
RESULTS = (("expected failure", "the task doesn't need the props"), ("fail", "pass"))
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


class Run(TypedDict):
    name: str
    props: bool
    passed: bool | None  # None: a check timed out or was flaky.
    checks: dict[str, str]
    reason: str
    attempts: int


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


def check_answers(
    options: Options,
    workspace: Path,
    answers: Path,
    failures: dict[str, str],
    attempts: dict[str, int] | None = None,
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
        passed = None if INCONCLUSIVE & set(checks.values()) else passed
        verdict = "inconclusive" if passed is None else RESULTS[props][passed]
        problems = reason or ", ".join(
            check if status == "FAILED" else f"{check} ({status})"
            for check, status in checks.items()
            if status != "PASSED"
        )
        print(f"{name} | {'full' if props else 'no props'} | {verdict} | {problems}")
        row = Run(
            name=name,
            props=props,
            passed=passed,
            checks=checks,
            reason=reason,
            attempts=(attempts or {}).get(name, 0),
        )
        runs.append(row)
    show_failures(labels, summaries)
    return runs


def show_failures(labels: dict[str, dict[str, str]], summaries: Summaries) -> None:
    for name, checks in labels.items():
        for check, label in checks.items():
            if summaries[label][0] != "PASSED":
                show_logs(name, check, summaries[label][1])


def finish(options: Options, answers: Path, runs: list[Run], **more: object) -> None:
    result = {"component": options.component, "runs": runs} | more
    (answers / "result.json").write_text(json.dumps(result, indent=2) + "\n", "utf-8")


def exit_code(runs: list[Run], *, failed: bool) -> int:
    unsure = INCONCLUSIVE_EXIT if any(run["passed"] is None for run in runs) else 0
    return 1 if failed else unsure


def tbhbdev(workspace: Path, *args: str) -> tuple[int, str, str]:
    # The launcher's lines name machines, so callers never print them.
    result = subprocess.run(  # nosec B603 B607
        ["tbhbdev", "agent", *args],
        cwd=workspace,
        env=bazel_env(),
        capture_output=True,
        text=True,
        errors="replace",
        check=False,
        start_new_session=True,  # Ctrl-C must not cut a launch in half.
    )
    return result.returncode, result.stdout, result.stderr


def save_answer(folder: Path, reply: str) -> dict[str, str]:
    blocks = TSX.findall(reply)
    if len(blocks) != 1:
        return {folder.name: "no single tsx block"}
    folder.mkdir()
    (folder / "answer.tsx").write_text(blocks[0][1], encoding="utf-8")
    return {}


def clean(workspace: Path, agent: str, live: set[str]) -> None:
    if not tbhbdev(workspace, "clean", "--force", agent)[0]:
        live.discard(agent)


@dataclass
class _Batch:
    component: str
    workspace: Path
    answers: Path
    stop: threading.Event = field(default_factory=threading.Event)
    live: set[str] = field(default_factory=set)
    failures: dict[str, str] = field(default_factory=dict)
    attempts: dict[str, int] = field(default_factory=dict)

    def launch_one(self, folder: str, model: dict[str, str], brief: Path) -> str | None:
        deadline = time.monotonic() + recovery.RETRY_WINDOW
        while True:
            agent = f"agent-use-{self.component}-{folder}-{secrets.token_hex(3)}"
            self.live.add(agent)
            code, _, err = tbhbdev(
                self.workspace,
                *("launch", "--profile", "scratch", "--no-tools"),
                *("--harness", model["harness"], "--model", model["model"]),
                *("--effort", model["effort"], "--timeout", "600"),
                *("--reason", f"agent use test {self.component}"),
                *(agent, str(brief)),
            )
            if not code:
                return agent
            if code not in recovery.RETRY_LAUNCH_CODES:
                self.stop.set()
                err_msg = recovery.launch_error(folder, model["harness"], code, err)
                raise ValueError(err_msg)
            self.live.discard(agent)  # The launcher cleans up a refused run itself.
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                self.stop.set()
                message = "couldn't run: no free slot"
                raise ValueError(message)
            if recovery.pause(self.stop, min(recovery.RETRY_INTERVAL, remaining)):
                return None

    def attempt(
        self, folder: str, model: dict[str, str]
    ) -> tuple[str | None, str | None]:
        brief = "brief-noprops.md" if "noprops" in folder else "brief.md"
        agent = self.launch_one(folder, model, self.answers / brief)
        if agent is None or self.stop.is_set():
            return None, None
        wait_code, wait_out, _ = tbhbdev(self.workspace, "wait", agent)
        log_code, log_out, _ = tbhbdev(self.workspace, "log", agent)
        if self.stop.is_set():
            return None, None
        if wait_code or log_code:
            if limit := recovery.find_limit(log_out, wait_out):
                self.stop.set()
                raise ValueError(limit)
            code, verb = (wait_code, "wait") if wait_code else (log_code, "log")
            reason = recovery.failure_reason(code, log_out, verb)
            clean(self.workspace, agent, self.live)
            return None, reason
        clean(self.workspace, agent, self.live)
        return log_out, None

    def exercise(self, folder: str, model: dict[str, str]) -> None:
        attempt = 1
        while True:
            if self.stop.is_set():
                return
            self.attempts[folder] = attempt
            reply, reason = self.attempt(folder, model)
            if reason is None:
                if reply is not None:
                    self.failures.update(save_answer(self.answers / folder, reply))
                return
            if attempt == recovery.MAX_ATTEMPTS:
                self.stop.set()
                message = f"{folder}: {reason}"
                raise ValueError(message)
            attempt += 1
            print(f"Retrying {folder} (attempt {attempt}): {reason}")


def launch_runs(
    component: str, workspace: Path, answers: Path, plan: dict[str, dict[str, str]]
) -> tuple[dict[str, str], dict[str, int], bool]:
    batch = _Batch(component, workspace, answers)
    with ThreadPoolExecutor(AT_ONCE) as pool:
        futures = [pool.submit(batch.exercise, *run) for run in plan.items()]
        try:
            for future in as_completed(futures):
                future.result()
        except BaseException:
            batch.stop.set()
            # Killing ends the waits. A launch that's under way ends by itself,
            # and only then can its run be killed.
            for agent in batch.live.copy():
                tbhbdev(workspace, "kill", agent)
            pool.shutdown()
            for agent in batch.live.copy():
                tbhbdev(workspace, "kill", agent)
                clean(workspace, agent, batch.live)
            raise
        finally:
            sys.stderr.writelines(
                f"Agent use: couldn't clean {a}\n" for a in [*batch.live]
            )
    return batch.failures, batch.attempts, bool(batch.live)


def run_agents(options: Options, workspace: Path, answers: Path) -> int:
    config = json.loads(options.models.read_bytes())
    plan: dict[str, dict[str, str]] = {}
    full: dict[str, list[str]] = {}
    skipped: dict[str, str] = {}
    for model in config["models"]:
        name = model["name"]
        if model["stage"] != 1:
            skipped[name] = f"stage {model['stage']}"
        elif model["harness"] not in HARNESSES:
            skipped[name] = f"no tool-free launch for {model['harness']} yet"
        else:
            full[name] = [f"{name}-{n + 1}" for n in range(config["runs"])]
            noprops = range(1, config["without_props"] + 1)
            folders = full[name] + [f"{name}-noprops-{n}" for n in noprops]
            plan |= dict.fromkeys(folders, model)
    answers.mkdir(parents=True, exist_ok=True)
    shutil.rmtree(answers)
    write_briefs(options, answers)
    failures, attempts, uncleaned = launch_runs(
        options.component, workspace, answers, plan
    )
    runs = check_answers(options, workspace, answers, failures, attempts)
    finish(options, answers, runs, skipped=skipped)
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
    unsupported = any(why.startswith("no ") for why in skipped.values())
    return 2 if uncleaned else exit_code(runs, failed=failed) or int(unsupported)


def check_saved(options: Options, workspace: Path, answers: Path) -> int:
    runs = check_answers(options, workspace, answers, {})
    finish(options, answers, runs)
    wrong = any(run["passed"] not in (run["props"], None) for run in runs)
    return exit_code(runs, failed=wrong)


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
    except (KeyboardInterrupt, OSError, KeyError, ValueError) as error:
        print(f"Agent use: {str(error) or 'interrupted'}", file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
