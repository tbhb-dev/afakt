# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""Reconcile an existing, healthy Compose deployment."""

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
ROLLBACK = Path("rollback-image")
REGISTRY_TAG = re.compile(r"[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}")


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


def update() -> None:
    tag, source = desired()
    target = tag.replace("+", "_")
    config = ENV.read_text()
    line = re.compile(r"^AFAKT_VERSION=(.*)$", re.MULTILINE)
    [previous] = line.findall(config)
    if not REGISTRY_TAG.fullmatch(previous):
        msg = "Expected one unquoted registry tag in .env"
        raise ValueError(msg)
    container = run("docker", "compose", "ps", "-q", "server")
    status = run(
        "docker",
        "inspect",
        "-f",
        "{{.Config.Image}} {{.State.Health.Status}}",
        container,
    )
    if status != f"{IMAGE}{previous} healthy":
        msg = "Expected healthy server matching .env"
        raise RuntimeError(msg)
    if blocked(tag, source) or target == previous:
        return

    # Refuse to replace a container whose rollback image is missing or retagged.
    running = run("docker", "inspect", "-f", "{{.Image}}", container)
    cached = run("docker", "image", "inspect", "-f", "{{.Id}}", IMAGE + previous)
    if running != cached:
        msg = "Local rollback image differs from running server"
        raise RuntimeError(msg)

    verify(tag)
    LOG.info("Updating server to %s", tag)
    os.environ["AFAKT_VERSION"] = target
    run("docker", "compose", "pull", "server", timeout=150)
    with TemporaryDirectory(dir=".") as directory:
        staged = Path(directory) / ".env"
        staged.write_text(line.sub(f"AFAKT_VERSION={target}", config))
        staged.chmod(0o600)
        marker = Path(directory) / FAILED
        marker.write_text(f"{source} {tag}\n")
        try:
            start(target)
            staged.replace(ENV)
        except UPDATE_ERRORS:
            LOG.exception("Update failed, restoring %s", previous)
            try:
                start(previous)
            finally:
                marker.replace(FAILED)
            raise
        rotate_images(previous, target, Path(directory))


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    update()
