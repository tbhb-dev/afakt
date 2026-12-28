# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""Reconcile an existing Compose deployment."""

# ruff: noqa: INP001
import json
import logging
import os
import re
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

LOG = logging.getLogger(__name__)
UPDATE_ERRORS = (OSError, subprocess.SubprocessError)
# A health check that printed something other than its checks with their results.
ANSWER_ERRORS = (AttributeError, TypeError, ValueError)
REMOTE = "https://github.com/tbhb-dev/afakt.git"
IMAGE = "ghcr.io/tbhb-dev/afakt-server:"
TAG = re.compile(r"v(\d+)\.(\d+)\.0-dev\.(\d+)\+[a-f0-9]{7,40}", re.ASCII)
ENV = Path(".env")
PIN = Path("pin")
SIGNERS = Path("allowed_signers")
FAILED = Path("failed-tag")
PENDING = Path("pending-update")
ROLLBACK = Path("rollback-image")
# Readiness checks of outside services, which no release repairs, each with what the
# server prints when it gives up at its start. The other checks are about its own files.
OUTSIDE = {
    "nats": "cannot connect to NATS",
    "postgresql": "cannot open PostgreSQL database",
    "temporal": "dial Temporal:",
}
REGISTRY_TAG = re.compile(r"[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}")
VERSION_LINE = re.compile(r"^AFAKT_VERSION=(.*)$", re.MULTILINE)


def run(*args: str, timeout: int = 45, stderr: int | None = None) -> str:
    # Fixed programs on the system service's PATH, no shell.
    return subprocess.run(  # noqa: S603
        args,
        check=True,
        text=True,
        stdout=subprocess.PIPE,
        stderr=stderr,
        timeout=timeout,
    ).stdout.strip()


def outage() -> str:
    """Name the outside services, if only they keep the server from being ready."""
    try:
        run(
            *("docker", "compose", "exec", "-T", "server"),
            *("/afakt", "server", "healthcheck"),
        )
    except subprocess.CalledProcessError as error:
        # A failing health check prints each readiness check with its result.
        try:
            checks = json.loads(error.output)
            failed = sorted(name for name, passed in checks.items() if not passed)
        except ANSWER_ERRORS:
            return ""
        return ", ".join(failed) if set(failed) <= OUTSIDE.keys() else ""
    except UPDATE_ERRORS:
        pass
    return ""


def start_outage() -> str:
    """Name the outside services that the server's last starts couldn't reach."""
    try:
        log = run(
            *("docker", "compose", "logs", "--no-log-prefix", "--tail", "20"),
            "server",
            stderr=subprocess.STDOUT,
        )
    except UPDATE_ERRORS:
        return ""
    return ", ".join(name for name, message in OUTSIDE.items() if message in log)


def unreachable(container: str) -> bool:
    """Say whether to leave the server alone because of an outage, and log why."""
    down = outage() if container else ""
    if down:
        LOG.warning("Leaving the server as it is, because it can't reach %s", down)
    return bool(down)


def desired() -> tuple[str, str]:
    if PIN.is_symlink() or PIN.exists():
        tag = PIN.read_text().strip()
        if not TAG.fullmatch(tag):
            msg = "Invalid dev tag in pin"
            raise ValueError(msg)
        return tag, "pin"

    refs = run("git", "ls-remote", "--refs", "--tags", REMOTE)
    versions = {}
    for ref in refs.splitlines():
        tag = ref.split("refs/tags/")[-1]
        if TAG.fullmatch(tag):
            versions[version(tag)] = tag
    return versions[max(versions)], "auto"


def verify(tag: str) -> None:
    with TemporaryDirectory() as repo:
        run("git", "init", "--bare", repo)
        git = ("git", "--git-dir", repo)
        ref = f"refs/tags/{tag}"
        run(*git, "fetch", "--depth=1", "--no-tags", REMOTE, ref)
        run(
            *git,
            "-c",
            f"gpg.ssh.allowedSignersFile={SIGNERS.absolute()}",
            "verify-tag",
            "FETCH_HEAD",
        )
        header = run(*git, "cat-file", "tag", "FETCH_HEAD").split("\n\n", 1)[0]
        if f"tag {tag}" not in header.splitlines():
            msg = "Signed tag name differs from requested release"
            raise ValueError(msg)


def start(version: str) -> None:
    os.environ["AFAKT_VERSION"] = version
    run(
        "docker",
        "compose",
        "up",
        "-d",
        "--pull",
        "never",
        "--wait",
        "--wait-timeout",
        "100",
        "server",
        timeout=135,
    )


def blocked(tag: str, source: str) -> bool:
    if not FAILED.exists():
        return False
    mode, failed = FAILED.read_text().strip().split()
    if mode == source == "pin" and tag == failed:
        return True
    if mode == source == "auto" and version(tag) <= version(failed):
        return True
    FAILED.unlink()
    return False


def version(tag: str) -> tuple[int, ...]:
    match = TAG.fullmatch(tag)
    if not match:
        msg = "Invalid dev tag in update state"
        raise ValueError(msg)
    return tuple(map(int, match.groups()))


def rotate_images(previous: str, target: str, directory: Path) -> None:
    # Retire only a rollback tag recorded by this installation.
    try:
        expired = ROLLBACK.read_text().strip() if ROLLBACK.exists() else ""
        staged = directory / ROLLBACK
        staged.write_text(previous + "\n")
        staged.replace(ROLLBACK)
        if expired not in {previous, target} and REGISTRY_TAG.fullmatch(expired):
            run("docker", "image", "rm", IMAGE + expired)
    except UPDATE_ERRORS:
        LOG.exception("Could not rotate local server images")


def stage_env(directory: Path, config: str, target: str) -> Path:
    staged = directory / ENV
    staged.write_text(VERSION_LINE.sub(f"AFAKT_VERSION={target}", config))
    staged.chmod(0o600)
    return staged


def read_pending() -> str:
    if PENDING.is_symlink() or not PENDING.exists():
        return ""
    tag = PENDING.read_text().strip()
    return tag if REGISTRY_TAG.fullmatch(tag) else ""


def check_server(previous: str, pending: str, config: str) -> tuple[str, bool] | None:
    container = run("docker", "compose", "ps", "-q", "server")
    if not container:
        return "", False
    status = run(
        "docker",
        "inspect",
        "-f",
        "{{.Config.Image}} {{.State.Health.Status}}",
        container,
    )
    image, health = status.split()
    if health != "healthy":
        return container, False
    if image == IMAGE + previous:
        PENDING.unlink(missing_ok=True)
        return container, True
    if pending and image == IMAGE + pending:
        with TemporaryDirectory(dir=".") as directory:
            root = Path(directory)
            stage_env(root, config, pending).replace(ENV)
            rotate_images(previous, pending, root)
        PENDING.unlink(missing_ok=True)
        LOG.info("Finished interrupted update to %s", pending)
        return None
    msg = "Healthy server's image differs from .env"
    raise RuntimeError(msg)


def check_rollback(container: str, previous: str) -> None:
    # Refuse to replace a container whose rollback image is missing or retagged.
    running = run("docker", "inspect", "-f", "{{.Image}}", container)
    cached = run("docker", "image", "inspect", "-f", "{{.Id}}", IMAGE + previous)
    if running != cached:
        msg = "Local rollback image differs from running server"
        raise RuntimeError(msg)


def restore(previous: str, tag: str, marker: Path) -> None:
    """Start previous again, and record tag as failed unless an outage failed it."""
    # Ask the new version before the old one replaces it.
    down = outage()
    try:
        start(previous)
    except UPDATE_ERRORS as error:
        # The old version worked a moment ago, so its reason counts too.
        down = down or outage() or start_outage()
        msg = f"Server is down: {tag} failed, and so did restoring {previous}"
        raise RuntimeError(msg) from error
    finally:
        if down:
            LOG.warning(
                "Not recording %s as failed, because of no connection to %s", tag, down
            )
        else:
            marker.replace(FAILED)
        PENDING.unlink(missing_ok=True)


def update() -> None:
    config = ENV.read_text()
    [previous] = VERSION_LINE.findall(config)
    if not REGISTRY_TAG.fullmatch(previous):
        msg = "Expected one unquoted registry tag in .env"
        raise ValueError(msg)
    pending = read_pending()
    state = check_server(previous, pending, config)
    if state is None:
        return
    container, healthy = state
    # Ask the server itself, because Docker's health status lags behind it.
    if unreachable(container):
        return
    tag, source = desired()
    target = tag.replace("+", "_")
    skip = blocked(tag, source) or target == previous
    if not healthy and (
        skip
        or (version(tag) <= version(previous.replace("_", "+")) and pending != target)
    ):
        msg = "Server isn't healthy, and there's no newer release to try"
        raise RuntimeError(msg)
    if skip:
        return
    if healthy:
        check_rollback(container, previous)

    verify(tag)
    LOG.info("Updating server to %s", tag)
    os.environ["AFAKT_VERSION"] = target
    run("docker", "compose", "pull", "server", timeout=150)
    # A pull can take long enough for an outage to start.
    if unreachable(container):
        return
    with TemporaryDirectory(dir=".") as directory:
        root = Path(directory)
        staged = stage_env(root, config, target)
        marker = root / FAILED
        marker.write_text(f"{source} {tag}\n")
        record = root / PENDING
        record.write_text(target + "\n")
        record.replace(PENDING)
        try:
            start(target)
            staged.replace(ENV)
        except UPDATE_ERRORS:
            LOG.exception("Update failed, restoring %s", previous)
            restore(previous, tag, marker)
            raise
        rotate_images(previous, target, root)
        PENDING.unlink(missing_ok=True)


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    update()
