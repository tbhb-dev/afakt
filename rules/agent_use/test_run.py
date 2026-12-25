# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words noprops

import json
import os
import shlex
import sys
from itertools import accumulate
from typing import TYPE_CHECKING

import pytest

from agent_use.run import CHECKS, main

if TYPE_CHECKING:
    from collections.abc import Callable
    from pathlib import Path

PAGES = ["index.md", "code/index.md", "accessibility/index.md"]
ARGS = [
    "widget",
    "design/tasks",
    "answers/widget",
    "instructions.md",
    "task.md",
    "models.json",
    *PAGES,
]


@pytest.fixture
def answers(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    workspace = tmp_path / "workspace"
    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(workspace))
    monkeypatch.chdir(tmp_path)
    monkeypatch.delenv("AFAKT_PYTHON_BIN", raising=False)
    return workspace / "answers/widget"


def test_briefs(
    answers: Path, tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    pages = [
        "# Overview\n\n```tsx\nOverviewExample\n```",
        "# Code\n\n## Props\n\n### Widget\n\n| Prop |\n\n## Usage",
        "# Access",
    ]
    names = [*ARGS[3:5], *PAGES]
    for name, contents in zip(names, ["Instructions", "Task", *pages], strict=True):
        path = tmp_path / name
        path.parent.mkdir(exist_ok=True)
        path.write_text(contents, encoding="utf-8")
    assert main([*ARGS, "--brief"]) == 0
    brief = (answers / "brief.md").read_text(encoding="utf-8")
    assert brief == "\n\n".join(["Instructions", *pages, "Task\n"])
    reduced = answers / "brief-noprops.md"
    assert reduced.read_text(encoding="utf-8") == (
        "Instructions\n\n# Overview\n\n# Code\n\n## Usage\n\n# Access\n\nTask\n"
    )
    brief_path = answers.relative_to(answers.parents[1]) / "brief-noprops.md"
    assert str(brief_path) in capsys.readouterr().out
    (tmp_path / "code/index.md").write_text("# Code\n", encoding="utf-8")
    assert main([*ARGS, "--brief"]) == 2
    assert "no Props section" in capsys.readouterr().err


def test_no_answers(answers: Path, capsys: pytest.CaptureFixture[str]) -> None:
    assert main([*ARGS, "--check"]) == 2
    assert str(answers.relative_to(answers.parents[1])) in capsys.readouterr().err


FAKE_BAZEL = r"""
import json, os, sys
from pathlib import Path

assert Path.cwd() == Path(os.environ["BUILD_WORKSPACE_DIRECTORY"])
assert not any(key.startswith("AFAKT_PYTHON_") or key in {
    "PYTHONPATH", "PYTHONNOUSERSITE", "PYTHONDONTWRITEBYTECODE",
    "PYTHONSAFEPATH", "UV_PYTHON", "UV_PYTHON_DOWNLOADS",
} for key in os.environ)
assert os.environ["PATH"] == str(Path(__file__).parent)
assert sys.argv[1:3] == ["test", "--keep_going"]
prefix = "//design/tasks:widget_"
checks = ("types", "imports", "raw_values", "use")
answers = {p.parent.name: p.read_text() for p in Path("answers/widget").glob("*/*.tsx")}
assert sys.argv[4:] == [
    prefix + name + "_" + check + "_test"
    for name in sorted(answers) for check in checks
]
case = os.environ.get("TEST_BAZEL_CASE")
if case == "build":
    sys.exit("analysis failed")
with Path(sys.argv[3].removeprefix("--build_event_json_file=")).open("w") as stream:
    stream.write('{}\n')
    for label in sys.argv[4:]:
        if case == "incomplete":
            break
        name, check = label.removeprefix(prefix).removesuffix("_test").split("_", 1)
        words = dict(word.split("=") for word in answers[name].split())
        status = words.get(check, "PASSED")
        Path("test.log").write_text("TS2322: fixture diagnostic\n")
        log = Path.cwd() / ("unavailable.log" if "lost" in words else "test.log")
        event = {"id": {"testSummary": {"label": label}}, "testSummary": {
            "overallStatus": status,
            "failed": [{"uri": log.as_uri()}] if status != "PASSED" else [],
        }}
        stream.write(json.dumps(event) + '\n')
sys.exit(3)
"""

FAKE_TBHBDEV = r"""
import json, os, signal, sys, time
from pathlib import Path

assert "PYTHONPATH" not in os.environ
calls = Path(__file__).with_name("calls")

def note(*words):
    with calls.open("a") as stream:
        stream.write(json.dumps(words) + "\n")

def until(event):
    deadline = time.monotonic() + 20
    while event and not any(
        verb == event[0] and f"-{event[1]}-" in name
        for verb, name, *_ in map(json.loads, calls.read_text().splitlines())
    ):
        assert time.monotonic() < deadline, f"never saw {event}"
        time.sleep(0.02)

assert os.getsid(0) == os.getpid(), "a terminal's Ctrl-C would reach this"
_, verb, *args = sys.argv[1:]
name = args[-2] if verb == "launch" else args[-1]
folder = name.removeprefix("agent-use-widget-").rsplit("-", 1)[0]
case = json.loads(os.environ["TEST_CASE"]).get(folder, {})
note(verb, name, *args)
print("secret-host", file=sys.stderr)
if verb == "launch":
    until(case.get("launch_until"))
    note("launched", name)
    print("launched on secret-host")
    sys.exit(case.get("refuse", 0))
if verb == "wait":
    time.sleep(0.3)
    if case.get("interrupt"):
        os.kill(int(os.environ["TEST_PID"]), signal.SIGINT)
    until(case.get("wait_until"))
    print("exit_code=0 host=secret-host")
    sys.exit(case.get("fail", 0))
if verb == "log":
    good = "" if "noprops" not in folder else "types=FAILED"
    print(case.get("reply", "```tsx\n" + case.get("code", good) + "\n```"))
sys.exit(case.get(verb, 0))
"""


def fake_program(folder: Path, name: str, source: str) -> None:
    script = folder / f"{name}.py"
    script.write_text(source, encoding="utf-8")
    command = shlex.join([sys.executable, "-I", "-S", str(script)])
    program = folder / name
    program.write_text(f'#!/bin/sh\nexec {command} "$@"\n', encoding="utf-8")
    program.chmod(0o755)


posix = pytest.mark.skipif(sys.platform == "win32", reason="The fakes need POSIX.")


@posix
@pytest.mark.parametrize(
    "scenario",
    [
        ({}, 0, "expected failure"),
        # tbhb-dev/afakt#1765: result.json keeps every status.
        ({"example-1": "imports=FAILED raw_values=FLAKY use=TIMEOUT"}, 3, "FLAKY"),
        ({"example-1": "types=FAILED lost=1"}, 1, "example-1 | full | fail | types"),
        ({"example-noprops-1": ""}, 1, "the task doesn't need the props"),
        ({"build": ""}, 2, "analysis failed"),
        ({"incomplete": ""}, 2, "did not report a verdict"),
        # tbhb-dev/afakt#1765: a timeout isn't the failure that the control needs.
        ({"example-noprops-1": "use=TIMEOUT"}, 3, "inconclusive | use (TIMEOUT)"),
        ({"example-1": "types=FAILED", "example-noprops-1": "use=FLAKY"}, 1, "FLAKY"),
    ],
)
def test_saved_answers(
    answers: Path,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    scenario: tuple[dict[str, str], int, str],
) -> None:
    contents, code, expected = scenario
    good = {"example-1": "", "example-noprops-1": "types=FAILED"}
    for name, text in good.items():
        folder = answers / name
        folder.mkdir(parents=True)
        (folder / "answer.tsx").write_text(contents.get(name, text), encoding="utf-8")
    fake_program(tmp_path, "bazelisk", FAKE_BAZEL)
    for key in (
        "PYTHONPATH",
        "PYTHONNOUSERSITE",
        "PYTHONDONTWRITEBYTECODE",
        "PYTHONSAFEPATH",
        "AFAKT_PYTHON_BIN",
        "AFAKT_PYTHON_TEST",
        "UV_PYTHON",
        "UV_PYTHON_DOWNLOADS",
    ):
        monkeypatch.setenv(key, "launcher-value")
    monkeypatch.setenv("PATH", f"shims:python-bin:{tmp_path}")
    if "incomplete" in contents:
        monkeypatch.delenv("AFAKT_PYTHON_BIN")
        monkeypatch.setenv("PATH", str(tmp_path))
    monkeypatch.setenv("TEST_BAZEL_CASE", next(iter(contents), ""))

    assert main([*ARGS, "--check"]) == code
    captured = capsys.readouterr()
    assert expected in captured.out + captured.err
    if code == 2:
        return
    for run in json.loads((answers / "result.json").read_bytes())["runs"]:
        text = contents.get(run["name"], good[run["name"]])
        words = dict(word.split("=") for word in text.split())
        assert run["checks"] == {check: words.get(check, "PASSED") for check in CHECKS}


type Trial = Callable[..., tuple[int, str, str, list[list[str]]]]


@pytest.fixture
def trial(
    answers: Path,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> Trial:
    for name in ["instructions.md", "task.md", *PAGES]:
        (tmp_path / name).parent.mkdir(exist_ok=True)
        (tmp_path / name).write_text("## Props\n", encoding="utf-8")
    fake_program(tmp_path, "bazelisk", FAKE_BAZEL)
    fake_program(tmp_path, "tbhbdev", FAKE_TBHBDEV)
    monkeypatch.setenv("PATH", str(tmp_path))
    monkeypatch.setenv("TEST_PID", str(os.getpid()))
    monkeypatch.setenv("PYTHONPATH", "launcher-value")
    (answers / "stale").mkdir(parents=True)
    (answers / "stale/answer.tsx").touch()

    def run(
        case: object = None, required: int = 3, **more: str
    ) -> tuple[int, str, str, list[list[str]]]:
        harnesses = {"claudia": "claude", "codey": "codex"} | more
        models = [
            {"name": name, "harness": harness, "model": f"{name}-model"}
            | {"effort": "high", "stage": 2 if name == "big" else 1}
            for name, harness in harnesses.items()
        ]
        config = {"runs": 3, "required": required, "without_props": 1}
        text = json.dumps(config | {"models": models})
        (tmp_path / "models.json").write_text(text, encoding="utf-8")
        monkeypatch.setenv("TEST_CASE", json.dumps(case or {}))
        code = main(ARGS)
        log = (tmp_path / "calls").read_text().splitlines()
        return code, *capsys.readouterr(), [json.loads(line) for line in log]

    return run


def cleaned(calls: list[list[str]]) -> set[str]:
    return {call[1] for call in calls if call[0] == "clean"}


@posix
def test_launches_every_run(answers: Path, trial: Trial) -> None:
    code, out, err, log = trial()
    assert code == 0
    assert "claudia | 3 of 3 | pass" in out
    assert "Not a full pass" not in out
    assert "secret-host" not in out + err
    assert "secret-host" not in (answers / "result.json").read_text(encoding="utf-8")
    assert not (answers / "stale").exists()
    launches = {call[1]: call[2:] for call in log if call[0] == "launch"}
    assert len(launches) == 8
    assert cleaned(log) == set(launches)
    name = next(n for n in launches if "-codey-noprops-1-" in n)
    assert launches[name] == [
        *("--profile", "scratch", "--no-tools", "--harness", "codex"),
        *("--model", "codey-model", "--effort", "high", "--timeout", "600"),
        *("--reason", "agent use test widget", name),
        str(answers / "brief-noprops.md"),
    ]
    running = accumulate({"launch": 1, "clean": -1}.get(call[0], 0) for call in log)
    assert max(running) <= 5
    for agent in launches:
        steps = [call for call in log if call[1] == agent and call[0] != "launched"]
        assert [call[0] for call in steps] == ["launch", "wait", "log", "clean"]
        assert steps[-1][2:] == ["--force", agent]
    code, _, err, log = trial({"codey-2": {"clean": 1}})
    assert len({call[1] for call in log if call[0] == "launch"}) == 16
    stuck = [call[1] for call in log if "-codey-2-" in call[1]][-1]
    assert (code, err) == (2, f"Agent use: couldn't clean {stuck}\n")


@posix
@pytest.mark.parametrize(
    "scenario",
    [
        ({"claudia-noprops-1": {"code": ""}}, 3, 1, "doesn't need the props"),
        ({"claudia-2": {"code": "use=FAILED"}}, 3, 1, "claudia | 2 of 3 | fail"),
        ({"claudia-2": {"code": "use=FAILED"}}, 2, 0, "claudia | 2 of 3 | pass"),
        ({"claudia-2": {"code": "use=TIMEOUT"}}, 3, 3, "2 of 3 | inconclusive"),
        ({"claudia-2": {"reply": "none"}}, 3, 1, "fail | no single tsx block"),
        ({"claudia-2": {"reply": "```tsx\n```\n" * 2}}, 3, 1, "fail | no single tsx"),
    ],
)
def test_model_verdicts(
    trial: Trial, scenario: tuple[dict[str, object], int, int, str]
) -> None:
    case, required, expected_code, expected = scenario
    code, out, _, log = trial(case, required)
    assert code == expected_code
    assert expected in out
    assert len(cleaned(log)) == 8


@posix
def test_skipped_models(answers: Path, trial: Trial) -> None:
    code, out, _, log = trial(gemma="agy", big="claude")
    assert code == 1
    assert "gemma | | not run: no tool-free launch for agy yet" in out
    assert "Not a full pass: 2 of 4 models didn't run." in out
    result = json.loads((answers / "result.json").read_text(encoding="utf-8"))
    reasons = {"gemma": "no tool-free launch for agy yet", "big": "stage 2"}
    assert result["skipped"] == reasons
    assert len(cleaned(log)) == 8
    # A run without any tsx block leaves Bazel nothing to check.
    every = {call[1].rsplit("-", 1)[0][17:]: {"reply": "no"} for call in log}
    code, out, _, _ = trial(every)
    assert code == 1
    assert "claudia | 0 of 3 | fail" in out


@posix
@pytest.mark.parametrize(
    "scenario",
    [
        ({"codey-1": {"refuse": 3, "kill": 1}}, "codey-1: launch exited 3"),
        ({"codey-1": {"fail": 124}}, "codey-1: wait exited 124"),
        ({"codey-1": {"interrupt": 1}}, "interrupted"),
    ],
)
def test_stops_every_run(
    answers: Path, trial: Trial, scenario: tuple[dict[str, dict[str, object]], str]
) -> None:
    case, reason = scenario
    # codey-1 ends the test once codey-3 waits. Then claudia-3 is still in its
    # launch, three runs are in their waits, and codey-noprops-1 is queued.
    case["codey-1"]["launch_until"] = ["wait", "codey-3"]
    case["claudia-3"] = {"launch_until": ["kill", "claudia-3"], "clean": 1}
    for folder in ("claudia-2", "codey-2", "codey-3"):
        case[folder] = {"wait_until": ["kill", folder]}
    code, out, err, log = trial(case)
    assert code == 2
    assert "secret-host" not in out + err
    assert (answers / "claudia-1/answer.tsx").exists()
    launched = {call[1] for call in log if call[0] == "launch"}
    assert cleaned(log) == launched
    assert len(launched) == 7  # Nothing starts after the failure.
    [stuck] = [name for name in launched if "-claudia-3-" in name]
    assert err == f"Agent use: couldn't clean {stuck}\nAgent use: {reason}\n"
    for agent in launched:
        steps = [call[0] for call in log if call[1] == agent]
        assert "clean" in steps[steps.index("launched") :]
        if "-claudia-2-" in agent:  # A kill ended its wait.
            assert steps[2:5] == ["wait", "kill", "log"]
        if "-claudia-3-" in agent:
            assert steps[-3:] == ["launched", "kill", "clean"]
