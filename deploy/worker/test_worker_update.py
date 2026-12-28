# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
import io
import json
import subprocess
import sys
import tarfile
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
    binary = tmp_path / "afakt-worker"
    binary.write_text(OLD)
    monkeypatch.setattr(worker, "BINARY", binary)
    monkeypatch.setattr(worker, "WINDOWS", False)
    monkeypatch.setattr(worker.platform, "system", lambda: "Linux")
    monkeypatch.setattr(worker.platform, "machine", lambda: "x86_64")
    monkeypatch.setattr(worker.time, "sleep", lambda _: None)
    events = []
    bundle_name = "afakt-linux_amd64.tar.gz"

    def command(*args: str, **_kwargs: int) -> str:
        if "ls-remote" in args:
            return f"id\trefs/tags/{NEW}\nid\trefs/tags/{OLD}"
        if "manifest" in args:
            assert args[-1] == "ghcr.io/tbhb-dev/afakt-bundle:" + NEW.replace("+", "_")
            return json.dumps(
                {
                    "layers": [
                        {
                            "annotations": {
                                "org.opencontainers.image.title": bundle_name + suffix
                            },
                            "digest": "sha256:" + "a" * 64,
                        }
                        for suffix in ("", ".sigstore.json")
                    ]
                }
            )
        if "blob" in args:
            path = Path(args[4])
            if path.name.endswith(".tar.gz"):
                content = NEW.encode()
                member = tarfile.TarInfo("afakt-worker")
                member.size = len(content)
                with tarfile.open(path, "w:gz") as archive:
                    archive.addfile(member, io.BytesIO(content))
            else:
                path.write_text("signature")
        if "verify-blob" in args:
            assert worker.IDENTITY in args
            assert Path(args[-1]).name == bundle_name
            events.append("verify")
        if "--version" in args:
            if args[0] != str(binary):
                assert events[-1] == "verify"
            return Path(args[0]).read_text()
        return ""

    def control(action: str) -> str:
        events.append(action)
        return "123"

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
    assert calls == ["verify", "start", "pid", "pid"]


@pytest.mark.parametrize("stopped", ["", "0"])
def test_repair_stopped_worker(
    calls: list[str], monkeypatch: pytest.MonkeyPatch, stopped: str
) -> None:
    def control(action: str) -> str:
        if action == "pid":
            return "123" if "start" in calls else stopped
        calls.append(action)
        return ""

    monkeypatch.setattr(worker, "service", control)
    worker.update()
    assert worker.BINARY.read_text() == NEW
    assert calls == ["verify", "start"]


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
@pytest.mark.parametrize("pids", [["2", "0", "3", "3"], ["0", "0"]])
def test_rollback(
    calls: list[str], monkeypatch: pytest.MonkeyPatch, pids: list[str], *, windows: bool
) -> None:
    monkeypatch.setattr(worker, "WINDOWS", windows)
    remaining = iter(pids)

    def control(action: str) -> str:
        if action == "pid":
            return next(remaining)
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
