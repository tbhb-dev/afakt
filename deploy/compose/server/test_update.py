# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
import os
import subprocess
from typing import TYPE_CHECKING

import pytest
import update

if TYPE_CHECKING:
    from pathlib import Path

OLD = "v0.1.0-dev.9_1234567"
NEW = "v0.1.0-dev.11_abcdef1"


@pytest.fixture
def starts(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> list[str]:
    monkeypatch.chdir(tmp_path)
    monkeypatch.setenv("AFAKT_VERSION", OLD)
    update.ENV.write_text(f"AFAKT_VERSION={OLD}\nOTHER=value\n")
    versions = []

    def command(*args: str, **_kwargs: int) -> str:
        if "ls-remote" in args:
            return "\n".join(
                f"id\trefs/tags/v0.1.0-dev.{n}+abcdef1" for n in (11, 9, 10)
            )
        if "inspect" in args:
            return f"{update.IMAGE}{OLD} healthy"
        if "up" in args:
            versions.append(os.environ["AFAKT_VERSION"])
        return ""

    monkeypatch.setattr(update, "run", command)
    monkeypatch.setattr(update, "verify", lambda _tag: None)
    return versions


def test_pin_then_resume(starts: list[str]) -> None:
    update.PIN.write_text(OLD.replace("_", "+"))
    update.update()
    assert starts == []
    update.PIN.unlink()
    update.update()
    assert starts == [NEW]
    assert update.ENV.read_text() == f"AFAKT_VERSION={NEW}\nOTHER=value\n"


def test_move_to_pin(starts: list[str]) -> None:
    update.PIN.write_text("v0.1.0-dev.8+1234567\n")
    update.update()
    assert starts == ["v0.1.0-dev.8_1234567"]


def test_invalid_pin(starts: list[str]) -> None:
    update.PIN.write_text("")
    with pytest.raises(ValueError, match="Invalid"):
        update.update()
    assert starts == []


@pytest.mark.parametrize("failure", ["pull", "up"])
def test_failure(
    starts: list[str],
    monkeypatch: pytest.MonkeyPatch,
    failure: str,
) -> None:
    run = update.run

    def fail(*args: str, **kwargs: int) -> str:
        result = run(*args, **kwargs)
        if failure in args and os.environ["AFAKT_VERSION"] == NEW:
            raise subprocess.CalledProcessError(1, args)
        return result

    monkeypatch.setattr(update, "run", fail)
    with pytest.raises(subprocess.CalledProcessError):
        update.update()
    assert starts == ([NEW, OLD] if failure == "up" else [])
    assert OLD in update.ENV.read_text()


def test_reject_wrong_signed_name(monkeypatch: pytest.MonkeyPatch) -> None:
    def command(*args: str) -> str:
        if "cat-file" in args:
            return "tag v0.1.0-dev.8+1234567\n\nmessage"
        return ""

    monkeypatch.setattr(update, "run", command)
    with pytest.raises(ValueError, match="Signed tag name"):
        update.verify(NEW.replace("_", "+"))


def test_missing_rollback(starts: list[str], monkeypatch: pytest.MonkeyPatch) -> None:
    run = update.run

    def command(*args: str) -> str:
        if "image" in args:
            raise subprocess.CalledProcessError(1, args)
        return run(*args)

    monkeypatch.setattr(update, "run", command)
    with pytest.raises(subprocess.CalledProcessError):
        update.update()
    assert starts == []
