# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""Update an installed worker from the release workflow's OCI bundle."""

# ruff: noqa: INP001
import json
import logging
import os
import platform
import re
import shutil
import sys
import time
from logging.handlers import RotatingFileHandler
from pathlib import Path
from tempfile import TemporaryDirectory

from update import FAILED, blocked, desired, run

WINDOWS = sys.platform == "win32"
MAC = sys.platform == "darwin"
ROOT = Path(__file__).resolve().parent
if WINDOWS:
    BINARY = ROOT / "bin/afakt.exe"
elif MAC:
    BINARY = ROOT / "bin/afakt"
else:
    BINARY = Path.home() / ".local/bin/afakt"
PACKAGE = "ghcr.io/tbhb-dev/afakt"
IDENTITY = (
    "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
)
# A stopping worker gives its jobs 55 seconds, and a service manager up to 90.
STOP_WAIT = 120
LOG = logging.getLogger(__name__)


def download(tag: str, directory: Path) -> Path:
    arch = {"amd64": "amd64", "x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}
    machine = arch[platform.machine().lower()]
    name = f"afakt-{platform.system().lower()}_{machine}{BINARY.suffix}"
    ref = PACKAGE + ":" + tag.replace("+", "_")
    manifest = json.loads(run("oras", "manifest", "fetch", ref))
    for filename in (name, name + ".sigstore.json"):
        [digest] = [
            layer["digest"]
            for layer in manifest["layers"]
            if layer["annotations"]["org.opencontainers.image.title"]
            in {filename, "./" + filename}
        ]
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
            msg = "Invalid layer digest"
            raise ValueError(msg)
        run(
            "oras",
            "blob",
            "fetch",
            "-o",
            str(directory / filename),
            PACKAGE + "@" + digest,
            timeout=150,
        )
    candidate = directory / name
    run(
        "cosign",
        "verify-blob",
        "--bundle",
        str(candidate) + ".sigstore.json",
        "--certificate-identity",
        IDENTITY,
        "--certificate-oidc-issuer",
        "https://token.actions.githubusercontent.com",
        str(candidate),
    )
    candidate.chmod(0o755)
    if run(str(candidate), "--version") != tag:
        msg = "Verified worker version differs from selected tag"
        raise ValueError(msg)
    return candidate


def service(action: str) -> str:
    if WINDOWS:
        command = {
            "stop": "Stop-Service afakt-worker",
            "start": "Start-Service afakt-worker",
            "pid": (
                "if ((Get-Service afakt-worker).Status -eq 'Running') "
                "{ (Get-Process afakt-worker).Id }"
            ),
        }[action]
        return run(
            "powershell.exe",
            "-NoProfile",
            "-Command",
            "$ErrorActionPreference='Stop'; " + command,
            timeout=STOP_WAIT,
        )
    if MAC:
        target = f"gui/{os.getuid()}/dev.afakt.worker"
        if action == "pid":
            match = re.search(
                r"(?m)^\s*pid = (\d+)$", run("launchctl", "print", target)
            )
            return match[1] if match else ""
        # A SIGTERM lets the jobs finish, and KeepAlive starts the new binary.
        if service("pid"):
            return run("launchctl", "kill", "SIGTERM", target)
        return run("launchctl", "kickstart", target)
    if action == "pid":
        return run(
            "systemctl",
            "--user",
            "show",
            "--property=MainPID",
            "--value",
            "afakt-worker",
        )
    return run("systemctl", "--user", "restart", "afakt-worker", timeout=STOP_WAIT)


def restart(old: str) -> None:
    service("start")
    deadline = time.monotonic() + STOP_WAIT
    pid = service("pid")
    # The old process may still be finishing its jobs.
    while pid in {"", "0", old} and time.monotonic() < deadline:
        time.sleep(1)
        pid = service("pid")
    time.sleep(15)
    if pid in {"", "0", old} or pid != service("pid"):
        msg = "Worker failed to stay running"
        raise RuntimeError(msg)


def update() -> None:
    tag, source = desired()
    if blocked(tag, source) or run(str(BINARY), "--version") == tag:
        return
    with TemporaryDirectory(dir=BINARY.parent) as directory:
        candidate = download(tag, Path(directory))
        backup = BINARY.with_suffix(".previous")
        shutil.copy2(BINARY, backup)
        old = service("pid")
        if old in {"", "0"}:
            msg = "Worker is stopped"
            raise RuntimeError(msg)
        LOG.info("Installing %s", tag)
        replaced = False
        try:
            if WINDOWS:
                service("stop")
            candidate.replace(BINARY)
            replaced = True
            restart(old)
        except Exception:
            LOG.exception("Worker update failed for %s, restoring previous worker", tag)
            if replaced:
                if WINDOWS:
                    service("stop")
                backup.replace(BINARY)
            if replaced or WINDOWS:
                restart(service("pid"))
            FAILED.write_text(f"{source} {tag}\n")
            raise


if __name__ == "__main__":
    os.chdir(BINARY.parent if WINDOWS else ROOT)
    if MAC or WINDOWS:
        logs = ROOT / "logs" if WINDOWS else Path.home() / "Library/Logs/dev.afakt"
        name = "afakt-worker.update.log" if WINDOWS else "worker.update.log"
        logging.basicConfig(
            level=logging.INFO,
            handlers=[
                RotatingFileHandler(logs / name, maxBytes=1048576, backupCount=3)
            ],
        )
    else:
        logging.basicConfig(level=logging.INFO)
    try:
        update()
    except Exception:
        LOG.exception("Worker update failed")
        sys.exit(1)
