# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
import json
import os
import signal
import subprocess
import sys
import time
from contextlib import suppress
from pathlib import Path
from typing import TYPE_CHECKING

import pytest
import update

if TYPE_CHECKING:
    from collections.abc import Callable

OLD = "v0.1.0-dev.9_1234567"
NEW = "v0.1.0-dev.11_abcdef1"
OLDER = "v0.1.0-dev.8_1234567"
UPDATER = (sys.executable, str(Path(__file__).with_name("update.py").absolute()))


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

    def verify(_tag: str) -> None:
        pass

    monkeypatch.setattr(update, "run", command)
    monkeypatch.setattr(update, "verify", verify)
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


DOCKER = r"""#!/bin/sh
set -eu
pause_at() {
    if [ "$1" = "${PAUSE_AT:-}" ]; then
        touch ready
        exec sleep 60
    fi
}
printf '%s %s\n' "$1" "$2" >> docker.log
case "$1 $2" in
    'compose ps')
        [ "$*" = 'compose ps -q server' ]
        awk '$2 ~ /^(healthy|starting|unhealthy)$/ { print $1 }' containers
        ;;
    'inspect -f')
        if [ "$3" = '{{.Image}}' ]; then
            printf 'local-image-id\n'
        else
            awk -v tag="$4" -v image="$IMAGE" '$1 == tag { print image $0 }' containers
        fi
        ;;
    'image inspect') printf 'local-image-id\n' ;;
    'image rm') ;;
    'compose pull') pause_at pull ;;
    'compose up')
        target=$AFAKT_VERSION
        from=$(awk 'NR == 1 { print $1 }' containers)
        printf '%s exited\n%s created\n' "$from" "$target" > containers
        pause_at "stopping $target"
        if [ "$target" != "$OLD" ] && [ "${START_FAILURE:-}" = conflict ]; then
            printf '%s created\n' "$target" > containers
            exit 1
        fi
        printf '%s starting\n' "$target" > containers
        pause_at "starting $target"
        if [ "$target" != "$OLD" ] && [ "${START_FAILURE:-}" = unhealthy ]; then
            printf '%s unhealthy\n' "$target" > containers
            exit 1
        fi
        printf '%s healthy\n' "$target" > containers
        pause_at "healthy $target"
        ;;
    *) exit 2 ;;
esac
"""

GIT = r"""#!/bin/sh
set -eu
printf '%s\n' "$*" >> git.log
[ ! -e offline ] || exit 1
case "$*" in
    ls-remote*) printf 'id\trefs/tags/%s\n' "$RELEASE" ;;
    *" fetch "*) printf '%s\n' "$*" | sed 's|.*refs/tags/||' > fetched ;;
    *" cat-file "*) printf 'tag %s\n' "$(cat fetched)" ;;
esac
"""


@pytest.fixture
def server(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    monkeypatch.chdir(tmp_path)
    home = tmp_path / "home"
    home.mkdir()
    monkeypatch.setenv("HOME", str(home))
    monkeypatch.setenv("PATH", str(tmp_path), prepend=os.pathsep)
    monkeypatch.setenv("OLD", OLD)
    monkeypatch.setenv("IMAGE", update.IMAGE)
    monkeypatch.setenv("RELEASE", NEW.replace("_", "+"))
    monkeypatch.delenv("PAUSE_AT", raising=False)
    monkeypatch.delenv("START_FAILURE", raising=False)
    for name, script in (("docker", DOCKER), ("git", GIT)):
        stub = tmp_path / name
        stub.write_text(script)
        stub.chmod(0o700)
    update.ENV.write_text(f"AFAKT_VERSION={OLD}\nOTHER=value\n")
    (tmp_path / "containers").write_text(f"{OLD} healthy\n")
    return tmp_path


def interrupt_update(server: Path, point: str) -> None:
    # The updater and stand-ins are the only members of this process group.
    env = {**os.environ, "PAUSE_AT": point}
    with subprocess.Popen(UPDATER, env=env, start_new_session=True) as process:
        try:
            ready = server / "ready"
            deadline = time.monotonic() + 10
            while not ready.exists() and process.poll() is None:
                assert time.monotonic() < deadline, f"Updater did not reach {point}"
                time.sleep(0.01)
            assert ready.exists(), f"Updater exited before {point}"
            process.terminate()
            assert process.wait(timeout=10) == -signal.SIGTERM
        finally:
            with suppress(ProcessLookupError):
                os.killpg(process.pid, signal.SIGKILL)


def run_update() -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        UPDATER, capture_output=True, text=True, timeout=15, check=False
    )


@pytest.mark.parametrize(
    ("target", "point", "next_state"),
    [
        (NEW, "healthy", "offline"),
        (NEW, "starting", "healthy"),
        (NEW, "starting", "starting"),
        (NEW, "stopping", "repair"),
        (NEW, "stopping", "conflict"),
        (NEW, "pull", "repair"),
        (OLDER, "healthy", "offline"),
        (OLDER, "starting", "starting"),
        (OLDER, "stopping", "repair"),
    ],
)
def test_resume_interrupted_update(
    server: Path,
    monkeypatch: pytest.MonkeyPatch,
    target: str,
    point: str,
    next_state: str,
) -> None:
    tag = target.replace("_", "+")
    if target == OLDER:
        update.PIN.write_text(tag)
    update.ROLLBACK.write_text("expired\n")
    containers = server / "containers"
    docker_log = server / "docker.log"
    git_log = server / "git.log"

    interrupt_update(server, point if point == "pull" else f"{point} {target}")
    assert update.ENV.read_text() == f"AFAKT_VERSION={OLD}\nOTHER=value\n"
    if point == "pull":
        assert not update.PENDING.exists()
    else:
        assert update.PENDING.read_text() == f"{target}\n"
    if point == "stopping":
        assert containers.read_text() == f"{OLD} exited\n{target} created\n"

    if next_state == "healthy":
        containers.write_text(f"{target} healthy\n")
    if next_state == "offline":
        (server / "offline").touch()
        if target == OLDER:
            update.PIN.write_text("invalid pin\n")
    if next_state == "conflict":
        monkeypatch.setenv("START_FAILURE", "conflict")

    docker_log.write_text("")
    git_log.write_text("")
    result = run_update()
    if next_state == "conflict":
        assert result.returncode == 1, result.stderr
        assert update.FAILED.read_text() == f"auto {tag}\n"
        assert update.ROLLBACK.read_text() == "expired\n"
        final = OLD
    else:
        assert result.returncode == 0, result.stderr
        assert update.ROLLBACK.read_text() == f"{OLD}\n"
        assert "image rm" in docker_log.read_text()
        final = target
    assert update.ENV.read_text() == f"AFAKT_VERSION={final}\nOTHER=value\n"
    assert containers.read_text() == f"{final} healthy\n"
    assert not update.PENDING.exists()

    if next_state in {"offline", "healthy"}:
        assert f"Finished interrupted update to {target}" in result.stderr
        assert not git_log.read_text()
        assert {"compose pull", "compose up"}.isdisjoint(
            docker_log.read_text().splitlines()
        )

    (server / "offline").unlink(missing_ok=True)
    if target == OLDER:
        update.PIN.write_text(tag)
    docker_log.write_text("")
    result = run_update()
    assert result.returncode == 0, result.stderr
    assert "compose up" not in docker_log.read_text()


@pytest.mark.parametrize("target", [NEW, OLDER])
@pytest.mark.parametrize("point", ["stopping", "healthy"])
def test_resume_interrupted_rollback(
    server: Path, monkeypatch: pytest.MonkeyPatch, target: str, point: str
) -> None:
    tag = target.replace("_", "+")
    if target == OLDER:
        update.PIN.write_text(tag)
    monkeypatch.setenv("START_FAILURE", "unhealthy")

    interrupt_update(server, f"{point} {OLD}")
    assert not update.FAILED.exists()
    assert update.PENDING.read_text() == f"{target}\n"
    result = run_update()
    assert result.returncode == 1, result.stderr
    assert (server / "containers").read_text() == f"{OLD} healthy\n"
    assert update.ENV.read_text() == f"AFAKT_VERSION={OLD}\nOTHER=value\n"
    source = "pin" if target == OLDER else "auto"
    assert update.FAILED.read_text() == f"{source} {tag}\n"
    assert not update.PENDING.exists()
    result = run_update()
    assert result.returncode == 0, result.stderr


@pytest.mark.parametrize(
    ("image", "record"),
    [
        ("other", ""),
        (NEW, ""),
        ("other", "valid"),
        (NEW, "stale"),
        (NEW, "malformed"),
        (NEW, "symlink"),
    ],
)
def test_manual_change_still_refused(server: Path, image: str, record: str) -> None:
    if record in {"valid", "stale"}:
        update.PENDING.write_text(f"{NEW}\n")
    if record == "stale":
        update.FAILED.write_text(f"auto {NEW.replace('_', '+')}\n")
        result = run_update()
        assert result.returncode == 0, result.stderr
        assert not update.PENDING.exists()
    if record == "malformed":
        update.PENDING.write_text(f"{NEW} another-tag\n")
    if record == "symlink":
        tag_file = server / "tag"
        tag_file.write_text(f"{NEW}\n")
        update.PENDING.symlink_to(tag_file)
    containers = server / "containers"
    status = f"{image} healthy\n"
    containers.write_text(status)
    docker_log = server / "docker.log"
    docker_log.write_text("")

    result = run_update()
    assert result.returncode == 1, result.stderr
    assert "Healthy server's image differs from .env" in result.stderr
    assert update.ENV.read_text() == f"AFAKT_VERSION={OLD}\nOTHER=value\n"
    assert containers.read_text() == status
    assert docker_log.read_text().splitlines() == ["compose ps", "inspect -f"]
    assert not update.ROLLBACK.exists()


def set_checks(
    monkeypatch: pytest.MonkeyPatch,
    answer: Callable[[], str | None],
    logs: str = "",
) -> list[tuple[str, ...]]:
    """Fail the health check with this output, show this log, and record programs."""
    run = update.run
    calls = []

    def command(*args: str, **kwargs: int) -> str:
        calls.append(args)
        if "logs" in args:
            return logs
        if "exec" in args and (output := answer()) is not None:
            raise subprocess.CalledProcessError(1, args, output=output)
        return run(*args, **kwargs)

    monkeypatch.setattr(update, "run", command)
    return calls


def checks(*failed: str) -> str:
    return json.dumps({"socket": True, "nats": True} | dict.fromkeys(failed, False))


@pytest.mark.parametrize("status", [*BROKEN[:3], None])
@pytest.mark.parametrize("failed", [("nats",), ("nats", "postgresql", "temporal")])
def test_outage_leaves_server(
    starts: list[str],
    monkeypatch: pytest.MonkeyPatch,
    caplog: pytest.LogCaptureFixture,
    status: str | None,
    failed: tuple[str, ...],
) -> None:
    # None is Docker still saying healthy, which lags behind the server.
    if status:
        set_server(monkeypatch, status)
    down = [True]
    calls = set_checks(monkeypatch, lambda: checks(*failed) if down else None)
    update.update()
    assert starts == []
    assert not update.FAILED.exists()
    assert not update.PENDING.exists()
    assert not any("pull" in call for call in calls)
    assert f"can't reach {', '.join(failed)}" in caplog.text
    down.clear()
    update.update()
    assert starts == [NEW]


@pytest.mark.parametrize(
    "output",
    [
        checks("database"),
        checks("nats", "database"),
        checks("nats", "socket"),
        checks("model_socket"),
        checks(),
        "",
        "[false]",
    ],
)
def test_other_reason_is_repaired(
    starts: list[str], monkeypatch: pytest.MonkeyPatch, output: str
) -> None:
    set_server(monkeypatch, f"{OLD} unhealthy")
    set_checks(monkeypatch, lambda: output)
    update.update()
    assert starts == [NEW]


@pytest.mark.parametrize("error", [OSError(), subprocess.TimeoutExpired("docker", 45)])
def test_no_answer_is_repaired(
    starts: list[str], monkeypatch: pytest.MonkeyPatch, error: Exception
) -> None:
    set_server(monkeypatch, f"{OLD} unhealthy")

    def answer() -> None:
        raise error

    set_checks(monkeypatch, answer)
    update.update()
    assert starts == [NEW]


def test_outage_during_pull(starts: list[str], monkeypatch: pytest.MonkeyPatch) -> None:
    calls = set_checks(
        monkeypatch,
        lambda: checks("nats") if any("pull" in call for call in calls) else None,
    )
    update.update()
    assert starts == []
    assert not update.FAILED.exists()
    assert not update.PENDING.exists()


# The new version answers, or it gave up at its start and only a log says why. Each case
# is that answer, whether the old version starts again, the log, and whether the new
# release is then recorded as failed.
@pytest.mark.parametrize(
    "case",
    [
        (checks("nats"), True, "", False),
        (checks("nats"), False, "", False),
        ("", False, "cannot connect to NATS, check URL", False),
        ("", False, "server: cannot open PostgreSQL database", False),
        ("", False, "dial Temporal: failed reaching server", False),
        ("", False, "the database is newer than this afakt", True),
        ("", True, "cannot connect to NATS, check URL", True),
        (checks("nats", "database"), True, "", True),
    ],
)
def test_outage_after_start(
    starts: list[str],
    monkeypatch: pytest.MonkeyPatch,
    case: tuple[str, bool, str, bool],
) -> None:
    answer, old_starts, log, recorded = case
    set_server(monkeypatch, f"{OLD} healthy", NEW, *([] if old_starts else [OLD]))
    monkeypatch.setattr(update, "check_rollback", lambda *_args: None)
    set_checks(monkeypatch, lambda: answer if starts == [NEW] else None, log)
    error = subprocess.CalledProcessError if old_starts else RuntimeError
    with pytest.raises(error):
        update.update()
    assert starts == [NEW, OLD]
    assert update.FAILED.exists() == recorded
    assert not update.PENDING.exists()
    assert OLD in update.ENV.read_text()
