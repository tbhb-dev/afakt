# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard what compare reports about stored and complete agent streams."""

import importlib
import io
import runpy
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path("ci/run").resolve()))

streams = importlib.import_module("agent-streams")

SCRIPT = str(Path("ci/run/agent-streams.py").resolve())
STDOUT = b"secret answer\nsecond line\n"
STDERR = b"warning\n"


@pytest.fixture
def evidence(tmp_path: Path) -> Path:
    """One start whose stored copy has three parts."""
    complete = tmp_path / "one" / "complete"
    stored = tmp_path / "one" / "stored"
    complete.mkdir(parents=True)
    stored.mkdir()
    (complete / "stdout").write_bytes(STDOUT)
    (complete / "stderr").write_bytes(STDERR)
    (stored / "00000.stdout").write_bytes(STDOUT[:5])
    (stored / "00001.stderr").write_bytes(STDERR)
    (stored / "00002.stdout").write_bytes(STDOUT[5:])
    (tmp_path / "manifest.json").write_text("{}\n")
    return tmp_path


def compare(folder: Path, **limits: int) -> tuple[int, str, str]:
    allowed = {"stream_limit": 100, "start_limit": 100, "parts": 3, **limits}
    argv = ["compare", "--evidence", str(folder)]
    for name, value in allowed.items():
        argv += [f"--{name.replace('_', '-')}", str(value)]
    out, err = io.StringIO(), io.StringIO()
    status = streams.main(argv, out, err)
    return status, out.getvalue(), err.getvalue()


def test_complete_copy_at_each_limit_passes(evidence: Path) -> None:
    status, out, err = compare(
        evidence, stream_limit=len(STDOUT), start_limit=len(STDOUT + STDERR)
    )
    assert (status, err) == (0, "")
    assert f"one/stdout complete_bytes={len(STDOUT)} " in out
    assert "longest_line=13\n" in out
    assert f"one bytes={len(STDOUT + STDERR)} parts=3\n" in out


def test_report_has_no_byte_of_a_stream(evidence: Path) -> None:
    (evidence / "one" / "stored" / "00002.stdout").write_bytes(b"other")
    _, out, err = compare(evidence)
    assert "secret" not in out + err
    assert "warning" not in out + err


@pytest.mark.parametrize(
    ("part", "offset"),
    [(STDOUT[5:-1], len(STDOUT) - 1), (b"", 5), (b"?" + STDOUT[6:], 5)],
)
def test_cut_or_changed_copy_is_reported(
    evidence: Path, part: bytes, offset: int
) -> None:
    (evidence / "one" / "stored" / "00002.stdout").write_bytes(part)
    status, out, err = compare(evidence)
    assert status == 1
    assert f"FAIL one/stdout: the stored copy differs from byte {offset}\n" in out
    assert err == "error: comparison-failed: 1 findings\n"


@pytest.mark.parametrize(
    ("limits", "finding"),
    [
        ({"stream_limit": len(STDOUT) - 1}, "one/stdout: over the stream limit"),
        ({"start_limit": len(STDOUT + STDERR) - 1}, "one: over the start limit"),
        ({"parts": 2}, "one: over the limit of 2 parts"),
    ],
)
def test_limit_breach_is_reported(
    evidence: Path, limits: dict[str, int], finding: str
) -> None:
    status, out, _ = compare(evidence, **limits)
    assert status == 1
    assert f"FAIL {finding}" in out


@pytest.mark.parametrize(
    "missing", ["one/complete/stdout", "one/complete/stderr", "one/stored"]
)
def test_missing_stream_is_refused(evidence: Path, missing: str) -> None:
    (evidence / missing).rename(evidence / "moved")
    status, _, err = compare(evidence / ".")
    assert status == 1
    assert err.startswith("error: evidence-unreadable: ")


def test_unknown_part_is_refused(evidence: Path) -> None:
    (evidence / "one" / "stored" / "00003.log").write_bytes(b"x")
    status, _, err = compare(evidence)
    assert status == 1
    assert "00003.log isn't a part of a stream" in err


def test_folder_without_a_start_is_refused(tmp_path: Path) -> None:
    status, _, err = compare(tmp_path)
    assert status == 1
    assert "has no start" in err


def test_missing_limit_is_a_usage_error() -> None:
    out, err = io.StringIO(), io.StringIO()
    assert streams.main(["compare"], out, err) == 1
    assert err.getvalue().startswith("error: usage: ")


def test_program_uses_the_real_streams(evidence: Path) -> None:
    argv = [
        "compare",
        *("--evidence", str(evidence)),
        *("--stream-limit", "1", "--start-limit", "100", "--parts", "3"),
    ]
    done = subprocess.run(
        [sys.executable, SCRIPT, *argv], capture_output=True, text=True, check=False
    )
    assert done.returncode == 1
    assert "FAIL one/stdout: over the stream limit of 1\n" in done.stdout
    assert done.stderr == "error: comparison-failed: 2 findings\n"


def test_program_exits_with_the_status(capsys: pytest.CaptureFixture[str]) -> None:
    real, sys.argv = sys.argv, [SCRIPT, "compare"]
    try:
        with pytest.raises(SystemExit) as stopped:
            runpy.run_path(SCRIPT, run_name="__main__")
    finally:
        sys.argv = real
    assert stopped.value.code == 1
    assert capsys.readouterr().err.startswith("error: usage: ")
