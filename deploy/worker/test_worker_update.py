# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
import json
import re
import subprocess
import sys
from pathlib import Path

import pytest

# The installers put both scripts together.
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "compose/server"))
import update
import worker_update as worker

OLD = "v0.1.0-dev.9+1234567"
NEW = "v0.1.0-dev.11+abcdef1"


@pytest.fixture
def calls(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> list[str]:
    monkeypatch.chdir(tmp_path)
    binary = tmp_path / "afakt"
    binary.write_text(OLD)
    monkeypatch.setattr(worker, "BINARY", binary)
    monkeypatch.setattr(worker, "WINDOWS", False)
    monkeypatch.setattr(worker.platform, "system", lambda: "Linux")
    monkeypatch.setattr(worker.platform, "machine", lambda: "x86_64")
    monkeypatch.setattr(worker.time, "sleep", lambda _: None)
    events = []

    def command(*args: str, **_kwargs: int) -> str:
        if "ls-remote" in args:
            return f"id\trefs/tags/{NEW}\nid\trefs/tags/{OLD}"
        if "manifest" in args:
            assert args[-1].endswith(NEW.replace("+", "_"))
            return json.dumps(
                {
                    "layers": [
                        {
                            "annotations": {
                                "org.opencontainers.image.title": "afakt-linux_amd64"
                                + suffix
                            },
                            "digest": "sha256:" + "a" * 64,
                        }
                        for suffix in ("", ".sigstore.json")
                    ]
                }
            )
        if "blob" in args:
            Path(args[4]).write_text(NEW)
        if "verify-blob" in args:
            assert worker.IDENTITY in args
            events.append("verify")
        if "--version" in args:
            if args[0] != str(binary):
                assert events[-1] == "verify"
            return Path(args[0]).read_text()
        return ""

    def control(action: str) -> str:
        events.append(action)
        return str(100 + events.count("start"))

    monkeypatch.setattr(update, "run", command)
    monkeypatch.setattr(worker, "run", command)
    monkeypatch.setattr(worker, "service", control)
    return events


def test_pin_and_resume(calls: list[str]) -> None:
    update.PIN.write_text(OLD)
    worker.update()
    assert not calls
    update.PIN.unlink()
    worker.update()
    assert worker.BINARY.read_text() == NEW
    assert calls == ["verify", "pid", "start", "pid", "pid"]


@pytest.mark.parametrize("failure", ["invalid pin", "blob", "verify-blob", "version"])
def test_rejected_update(
    calls: list[str], monkeypatch: pytest.MonkeyPatch, failure: str
) -> None:
    run = worker.run
    if failure == "invalid pin":
        update.PIN.write_text("")

    def fail(*args: str, **kwargs: int) -> str:
        if failure in args:
            raise subprocess.CalledProcessError(1, args)
        if failure == "version" and "--version" in args:
            return OLD
        return run(*args, **kwargs)

    monkeypatch.setattr(worker, "run", fail)
    with pytest.raises((ValueError, subprocess.CalledProcessError)):
        worker.update()
    assert worker.BINARY.read_text() == OLD
    assert "start" not in calls


@pytest.mark.parametrize("windows", [True, False])
def test_rollback(
    calls: list[str], monkeypatch: pytest.MonkeyPatch, *, windows: bool
) -> None:
    monkeypatch.setattr(worker, "WINDOWS", windows)
    # The old process outlives the start while it finishes its jobs.
    pids = iter(["1", "1", "2", "0", "3", "3", "4", "4"])

    def control(action: str) -> str:
        if action == "pid":
            return next(pids)
        calls.append(action + worker.BINARY.read_text())
        return ""

    monkeypatch.setattr(worker, "service", control)
    with pytest.raises(RuntimeError, match="stay running"):
        worker.update()
    assert worker.BINARY.read_text() == OLD
    worker.update()
    assert calls == (
        ["verify", "stop" + OLD, "start" + NEW, "stop" + NEW, "start" + OLD]
        if windows
        else ["verify", "start" + NEW, "start" + OLD]
    )


def test_mac_restart_keeps_the_jobs(monkeypatch: pytest.MonkeyPatch) -> None:
    ran = []

    def command(*args: str, **_kwargs: int) -> str:
        ran.append(args[1])
        return "\tpid = 7"

    monkeypatch.setattr(worker, "MAC", True)
    monkeypatch.setattr(worker, "WINDOWS", False)
    monkeypatch.setattr(worker.os, "getuid", lambda: 1, raising=False)
    monkeypatch.setattr(worker, "run", command)
    worker.service("start")
    assert ran == ["print", "kill"]


def test_service_managers_outwait_the_worker() -> None:
    # The worker gives jobs 45 seconds and 10 more to end once canceled.
    for name, before in (
        ("afakt-worker.service", r"TimeoutStopSec="),
        ("dev.afakt.worker.plist", r"ExitTimeOut</key>\s*<integer>"),
        ("install-worker.ps1", r"<stoptimeout>"),
    ):
        text = (Path(__file__).resolve().parent / name).read_text()
        assert [int(n) > 55 for n in re.findall(before + r"(\d+)", text)] == [True]
