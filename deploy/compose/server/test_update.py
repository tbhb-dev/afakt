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
        if "ps" in args:
            return "container"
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
    update.ROLLBACK.write_text("older")

    def fail(*args: str, **kwargs: int) -> str:
        assert "rm" not in args
        result = run(*args, **kwargs)
        if failure in args and os.environ["AFAKT_VERSION"] == NEW:
            raise subprocess.CalledProcessError(1, args)
        return result

    monkeypatch.setattr(update, "run", fail)
    with pytest.raises(subprocess.CalledProcessError):
        update.update()
    assert starts == ([NEW, OLD] if failure == "up" else [])
    assert OLD in update.ENV.read_text()
    assert update.ROLLBACK.read_text() == "older"
    if failure == "up":
        update.update()
        assert starts == [NEW, OLD]
        update.PIN.write_text(OLD.replace("_", "+"))
        update.update()
        assert not update.FAILED.exists()
    else:
        assert not update.FAILED.exists()


def set_server(monkeypatch: pytest.MonkeyPatch, status: str, *broken: str) -> None:
    """Report this image and health, and let these versions fail to start."""
    run = update.run

    def command(*args: str, **kwargs: int) -> str:
        if "image" in args:
            raise subprocess.CalledProcessError(1, args)
        if "ps" in args and not status:
            return ""
        if "inspect" in args:
            return update.IMAGE + status
        result = run(*args, **kwargs)
        if "up" in args and os.environ["AFAKT_VERSION"] in broken:
            raise subprocess.CalledProcessError(1, args)
        return result

    monkeypatch.setattr(update, "run", command)


BROKEN = [f"{OLD} unhealthy", f"{OLD} starting", f"{NEW} unhealthy", ""]


@pytest.mark.parametrize("status", BROKEN)
def test_repair_broken_server(
    starts: list[str], monkeypatch: pytest.MonkeyPatch, status: str
) -> None:
    set_server(monkeypatch, status)
    update.FAILED.write_text("auto v0.1.0-dev.10+abcdef1")
    update.update()
    assert starts == [NEW]
    assert NEW in update.ENV.read_text()


@pytest.mark.parametrize("status", BROKEN)
def test_broken_server_skips_failed_release(
    starts: list[str], monkeypatch: pytest.MonkeyPatch, status: str
) -> None:
    set_server(monkeypatch, status, OLD, NEW)
    with pytest.raises(RuntimeError, match="Server is down"):
        update.update()
    assert starts == [NEW, OLD]
    assert OLD in update.ENV.read_text()
    with pytest.raises(RuntimeError, match="no newer release"):
        update.update()
    assert starts == [NEW, OLD]


def test_broken_server_refuses_older_pin(
    starts: list[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    set_server(monkeypatch, f"{OLD} unhealthy")
    update.PIN.write_text("v0.1.0-dev.8+1234567")
    with pytest.raises(RuntimeError, match="no newer release"):
        update.update()
    assert starts == []


def test_image_changed_by_hand(
    starts: list[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    set_server(monkeypatch, "other healthy")
    with pytest.raises(RuntimeError, match=r"differs from \.env"):
        update.update()
    assert starts == []


@pytest.fixture
def signed_repo(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> str:
    monkeypatch.chdir(tmp_path)
    monkeypatch.setenv("GIT_CONFIG_GLOBAL", str(tmp_path / "gitconfig"))
    monkeypatch.setenv("GIT_CONFIG_NOSYSTEM", "1")
    git = update.run
    git("git", "config", "--global", "safe.bareRepository", "explicit")
    git(
        "git", "config", "--global", f"url.{tmp_path.as_uri()}.insteadOf", update.REMOTE
    )
    git("git", "init")
    git("git", "config", "user.name", "Test")
    git("git", "config", "user.email", "test@example.org")
    git("git", "config", "gpg.format", "ssh")
    git("git", "commit", "--allow-empty", "-m", "release")
    for key in ("trusted", "unknown"):
        git("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
    update.SIGNERS.write_text("release " + (tmp_path / "trusted.pub").read_text())
    return NEW.replace("_", "+")


@pytest.mark.parametrize("key", ["trusted", "unknown", "unsigned"])
def test_verify(signed_repo: str, key: str) -> None:
    if key == "unsigned":
        update.run("git", "tag", "-a", signed_repo, "-m", "release")
    else:
        update.run("git", "tag", "-u", f"./{key}", signed_repo, "-m", "release")
    if key == "trusted":
        update.verify(signed_repo)
    else:
        with pytest.raises(subprocess.CalledProcessError, match="verify-tag"):
            update.verify(signed_repo)


def test_reject_wrong_signed_name(signed_repo: str) -> None:
    update.run("git", "tag", "-u", "./trusted", "other", "-m", "release")
    update.run("git", "update-ref", f"refs/tags/{signed_repo}", "refs/tags/other")
    with pytest.raises(ValueError, match="Signed tag name"):
        update.verify(signed_repo)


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


@pytest.mark.parametrize("failed", ["11", "12"])
def test_skip_failed_or_older(starts: list[str], failed: str) -> None:
    update.FAILED.write_text(f"auto v0.1.0-dev.{failed}+abcdef1")
    update.update()
    assert starts == []


def test_newer_release(starts: list[str]) -> None:
    update.FAILED.write_text("auto v0.1.0-dev.10+abcdef1")
    update.update()
    assert starts == [NEW]
    assert not update.FAILED.exists()


def test_change_failed_pin(starts: list[str]) -> None:
    tag = NEW.replace("_", "+")
    update.FAILED.write_text(f"pin {tag}")
    update.PIN.write_text(tag)
    update.update()
    assert starts == []
    update.PIN.write_text("v0.1.0-dev.8+1234567")
    update.update()
    assert starts == ["v0.1.0-dev.8_1234567"]


@pytest.mark.parametrize("expired", ["older", "in-use", OLD, NEW])
def test_rotate_images(
    starts: list[str], monkeypatch: pytest.MonkeyPatch, expired: str
) -> None:
    update.ROLLBACK.write_text(expired)
    removed = []
    run = update.run

    def command(*args: str, **kwargs: int) -> str:
        if "rm" in args:
            assert NEW in update.ENV.read_text()
            removed.append(args)
            if expired == "in-use":
                raise subprocess.CalledProcessError(1, args)
        return run(*args, **kwargs)

    monkeypatch.setattr(update, "run", command)
    update.update()
    assert starts == [NEW]
    assert update.ROLLBACK.read_text().strip() == OLD
    expected = [("docker", "image", "rm", update.IMAGE + expired)]
    assert removed == (expected if expired not in {OLD, NEW} else [])
