# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words noprops

import json
import os
import shlex
import sys
from typing import TYPE_CHECKING

import pytest

from agent_use.run import main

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
calls = Path(os.environ["TEST_CALLS"])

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


@posix
def test_result_keeps_every_status(
    answers: Path, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    (answers / "example-1").mkdir(parents=True)
    text = "imports=FAILED raw_values=FLAKY use=TIMEOUT"
    (answers / "example-1/answer.tsx").write_text(text, encoding="utf-8")
    fake_program(tmp_path, "bazelisk", FAKE_BAZEL)
    monkeypatch.setenv("PATH", str(tmp_path))
    assert main([*ARGS, "--check"]) == 3
    result = json.loads((answers / "result.json").read_text(encoding="utf-8"))
    assert result["runs"][0]["passed"] is None
    assert result["runs"][0]["checks"] == {
        "types": "PASSED",
        "imports": "FAILED",
        "raw_values": "FLAKY",
        "use": "TIMEOUT",
    }


@pytest.fixture
def calls(
    answers: Path, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> Callable[[], list[list[str]]]:
    for name in ["instructions.md", "task.md", *PAGES]:
        (tmp_path / name).parent.mkdir(exist_ok=True)
        (tmp_path / name).write_text("## Props\n", encoding="utf-8")
    fake_program(tmp_path, "bazelisk", FAKE_BAZEL)
    fake_program(tmp_path, "tbhbdev", FAKE_TBHBDEV)
    log = tmp_path / "calls"
    log.touch()
    monkeypatch.setenv("PATH", str(tmp_path))
    monkeypatch.setenv("TEST_CALLS", str(log))
    monkeypatch.setenv("TEST_PID", str(os.getpid()))
    monkeypatch.setenv("TEST_CASE", "{}")
    monkeypatch.setenv("PYTHONPATH", "launcher-value")
    (answers / "stale").mkdir(parents=True)
    (answers / "stale/answer.tsx").touch()
    return lambda: [json.loads(line) for line in log.read_text().splitlines()]


def write_models(folder: Path, required: int = 3, **harnesses: str) -> None:
    harnesses = {"claudia": "claude", "codey": "codex"} | harnesses
    models = [
        {"name": name, "harness": harness, "model": f"{name}-model", "effort": "high"}
        | {"stage": 2 if name == "big" else 1}
        for name, harness in harnesses.items()
    ]
    config = {"runs": 3, "required": required, "without_props": 1, "models": models}
    (folder / "models.json").write_text(json.dumps(config), encoding="utf-8")


def cleaned(calls: list[list[str]]) -> set[str]:
    return {call[1] for call in calls if call[0] == "clean"}


@posix
def test_launches_every_run(
    answers: Path,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    calls: Callable[[], list[list[str]]],
) -> None:
    write_models(tmp_path)
    assert main(ARGS) == 0
    output = capsys.readouterr()
    assert "claudia | 3 of 3 | pass" in output.out
    assert "Not a full pass" not in output.out
    assert "secret-host" not in output.out + output.err
    assert "secret-host" not in (answers / "result.json").read_text(encoding="utf-8")
    assert not (answers / "stale").exists()
    log = calls()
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
    running = most = 0
    for call in log:
        running += {"launch": 1, "clean": -1}.get(call[0], 0)
        most = max(most, running)
    assert most <= 5
    for agent in launches:
        steps = [call for call in log if call[1] == agent and call[0] != "launched"]
        assert [call[0] for call in steps] == ["launch", "wait", "log", "clean"]
        assert steps[-1][2:] == ["--force", agent]
    assert main(ARGS) == 0
    assert len({call[1] for call in calls() if call[0] == "launch"}) == 16


BLOCK = "```tsx\n\n```\n"


@posix
@pytest.mark.parametrize(
    "scenario",
    [
        ({"claudia-noprops-1": {"code": ""}}, 3, 1, "doesn't need the props"),
        ({"claudia-2": {"code": "use=FAILED"}}, 3, 1, "claudia | 2 of 3 | fail"),
        ({"claudia-2": {"code": "use=FAILED"}}, 2, 0, "claudia | 2 of 3 | pass"),
        ({"claudia-2": {"code": "use=TIMEOUT"}}, 3, 3, "2 of 3 | inconclusive"),
        ({"claudia-2": {"reply": "none"}}, 3, 1, "fail | no single tsx block"),
        ({"claudia-2": {"reply": BLOCK * 2}}, 3, 1, "fail | no single tsx block"),
    ],
)
def test_model_verdicts(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    calls: Callable[[], list[list[str]]],
    scenario: tuple[dict[str, object], int, int, str],
) -> None:
    case, required, code, expected = scenario
    write_models(tmp_path, required)
    monkeypatch.setenv("TEST_CASE", json.dumps(case))
    assert main(ARGS) == code
    assert expected in capsys.readouterr().out
    assert len(cleaned(calls())) == 8


@posix
def test_skipped_models(
    answers: Path,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    calls: Callable[[], list[list[str]]],
) -> None:
    write_models(tmp_path, gemma="agy", big="claude")
    assert main(ARGS) == 1
    output = capsys.readouterr().out
    assert "gemma | | not run: no tool-free launch for agy yet" in output
    assert "Not a full pass: 2 of 4 models didn't run." in output
    result = json.loads((answers / "result.json").read_text(encoding="utf-8"))
    assert result["skipped"] == [
        {"model": "gemma", "reason": "no tool-free launch for agy yet"},
        {"model": "big", "reason": "stage 2"},
    ]
    assert len(cleaned(calls())) == 8
    # A run without any tsx block leaves Bazel nothing to check.
    every = {call[1].rsplit("-", 1)[0][17:]: {"reply": "no"} for call in calls()}
    monkeypatch.setenv("TEST_CASE", json.dumps(every))
    assert main(ARGS) == 1
    assert "claudia | 0 of 3 | fail" in capsys.readouterr().out


@posix
@pytest.mark.parametrize(
    "scenario",
    [
        ({"codey-1": {"refuse": 3}}, "codey-1: launch exited 3"),
        ({"codey-1": {"fail": 124}}, "codey-1: wait exited 124"),
        ({"codey-1": {"log": 1}}, "codey-1: log exited 1"),
        ({"codey-1": {"interrupt": 1}}, "interrupted"),
    ],
)
def test_stops_every_run(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    calls: Callable[[], list[list[str]]],
    scenario: tuple[dict[str, object], str],
) -> None:
    case, reason = scenario
    write_models(tmp_path)
    # codey-1 ends the test once codey-3 waits. Then claudia-3 is still in its
    # launch, three runs are in their waits, and codey-noprops-1 is queued.
    case["codey-1"]["launch_until"] = ["wait", "codey-3"]
    case["claudia-3"] = {"launch_until": ["kill", "claudia-3"], "clean": 1}
    for folder in ("claudia-2", "codey-2", "codey-3"):
        case[folder] = {"wait_until": ["kill", folder]}
    monkeypatch.setenv("TEST_CASE", json.dumps(case))
    assert main(ARGS) == 2
    output = capsys.readouterr()
    assert reason in output.err
    assert "couldn't clean up agent-use-widget-claudia-3-" in output.err
    assert "secret-host" not in output.out + output.err
    assert (tmp_path / "workspace/answers/widget/claudia-1/answer.tsx").exists()
    log = calls()
    launched = {call[1] for call in log if call[0] == "launch"}
    assert cleaned(log) == launched
    assert len(launched) == 7  # Nothing starts after the failure.
    for agent in launched:
        steps = [call[0] for call in log if call[1] == agent]
        assert "clean" in steps[steps.index("launched") :]
        if "-claudia-2-" in agent:  # A kill ended its wait.
            assert steps[2:5] == ["wait", "kill", "log"]
        if "-claudia-3-" in agent:
            assert steps[-3:] == ["launched", "kill", "clean"]
