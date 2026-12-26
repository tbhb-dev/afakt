# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words noprops

import json
import shlex
import sys
from typing import TYPE_CHECKING

import pytest

from agent_use.run import main

if TYPE_CHECKING:
    from pathlib import Path

PAGES = ["index.md", "code/index.md", "accessibility/index.md"]
ARGS = [
    "widget",
    "design/tasks",
    "answers/widget",
    "instructions.md",
    "task.md",
    *PAGES,
]


@pytest.fixture
def answers(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    workspace = tmp_path / "workspace"
    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(workspace))
    monkeypatch.chdir(tmp_path)
    return workspace / "answers/widget"


def test_briefs(
    answers: Path, tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    pages = [
        "# Overview\n\n```tsx\nOverviewExample\n```",
        "# Code\n\n## Props\n\n### Widget\n\n| Prop |\n\n## Usage",
        "# Access",
    ]
    for name, contents in zip(ARGS[3:], ["Instructions", "Task", *pages], strict=True):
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


def test_manual_options(answers: Path, capsys: pytest.CaptureFixture[str]) -> None:
    assert main(ARGS) == 0
    assert "--brief" in (output := capsys.readouterr().out)
    assert "--check" in output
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
assert sys.argv[4:] == [
    prefix + name + "_" + check + "_test"
    for name in ("example-1", "example-noprops-1") for check in checks
]
case = os.environ["TEST_BAZEL_CASE"]
if case == "build":
    sys.exit("analysis failed")
with Path(sys.argv[3].removeprefix("--build_event_json_file=")).open("w") as stream:
    stream.write('{}\n')
    for label in sys.argv[4:]:
        if case == "incomplete":
            break
        failed = label.endswith("_types_test") and (
            "noprops" in label or case == "wrong"
        )
        failed = failed and case != "control-passes"
        Path("test.log").write_text("TS2322: fixture diagnostic\n")
        log = Path.cwd() / ("unavailable.log" if case == "wrong" else "test.log")
        event = {"id": {"testSummary": {"label": label}}, "testSummary": {
            "overallStatus": "FAILED" if failed else "PASSED",
            "failed": [{"uri": log.as_uri()}] if failed else [],
        }}
        stream.write(json.dumps(event) + '\n')
sys.exit(0 if case == "control-passes" else 3)
"""


@pytest.mark.skipif(sys.platform == "win32", reason="The fake uses a POSIX launcher.")
@pytest.mark.parametrize(
    "scenario",
    [
        ("good", 0, "expected failure"),
        ("wrong", 1, "example-1 | full | fail | types"),
        ("control-passes", 1, "the task doesn't need the props"),
        ("build", 2, "analysis failed"),
        ("incomplete", 2, "did not report a verdict"),
    ],
)
def test_saved_answers(
    answers: Path,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    scenario: tuple[str, int, str],
) -> None:
    case, code, expected = scenario
    for name in ("example-1", "example-noprops-1"):
        folder = answers / name
        folder.mkdir(parents=True)
        (folder / "answer.tsx").touch()
    fake = tmp_path / "bazelisk"
    script = tmp_path / "fake.py"
    script.write_text(FAKE_BAZEL, encoding="utf-8")
    command = shlex.join([sys.executable, str(script)])
    fake.write_text(f'#!/bin/sh\nexec {command} "$@"\n', encoding="utf-8")
    fake.chmod(0o755)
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
    if case == "control-passes":
        monkeypatch.delenv("AFAKT_PYTHON_BIN")
        monkeypatch.setenv("PATH", str(tmp_path))
    monkeypatch.setenv("TEST_BAZEL_CASE", case)

    assert main([*ARGS, "--check"]) == code
    captured = capsys.readouterr()
    assert expected in captured.out + captured.err
    if case == "good":
        assert "TS2322: fixture diagnostic" in captured.out
        assert json.loads((answers / "result.json").read_text(encoding="utf-8")) == {
            "component": "widget",
            "runs": [
                {"name": "example-1", "props": True, "passed": True, "failed": []},
                {
                    "name": "example-noprops-1",
                    "props": False,
                    "passed": False,
                    "failed": ["types"],
                },
            ],
        }
