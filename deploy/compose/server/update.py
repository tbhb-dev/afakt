# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""Reconcile an existing Compose deployment."""

# ruff: noqa: INP001
import logging
import os
import re
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

LOG = logging.getLogger(__name__)
UPDATE_ERRORS = (OSError, subprocess.SubprocessError)
REMOTE = "https://github.com/tbhb-dev/afakt.git"
IMAGE = "ghcr.io/tbhb-dev/afakt-server:"
TAG = re.compile(r"v(\d+)\.(\d+)\.0-dev\.(\d+)\+[a-f0-9]{7,40}", re.ASCII)
ENV = Path(".env")
PIN = Path("pin")
SIGNERS = Path("allowed_signers")
FAILED = Path("failed-tag")
PENDING = Path("pending-update")
ROLLBACK = Path("rollback-image")
REGISTRY_TAG = re.compile(r"[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}")
VERSION_LINE = re.compile(r"^AFAKT_VERSION=(.*)$", re.MULTILINE)


def run(*args: str, timeout: int = 45) -> str:
    # Fixed programs on the system service's PATH, no shell.
    return subprocess.run(  # noqa: S603
        args, check=True, text=True, stdout=subprocess.PIPE, timeout=timeout
    ).stdout.strip()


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
        timeout=175,  # The old server's stop can take 40 seconds.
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
            try:
                start(previous)
            except UPDATE_ERRORS as error:
                msg = f"Server is down: {tag} failed, and so did restoring {previous}"
                raise RuntimeError(msg) from error
            finally:
                marker.replace(FAILED)
                PENDING.unlink(missing_ok=True)
            raise
        rotate_images(previous, target, root)
        PENDING.unlink(missing_ok=True)


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    update()
