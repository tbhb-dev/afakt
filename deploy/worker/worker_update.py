# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
"""Update an installed worker from the release workflow's OCI bundle."""

# ruff: noqa: INP001
import ctypes
import json
import logging
import os
import platform
import re
import shutil
import sys
import tarfile
import time
from logging.handlers import RotatingFileHandler
from pathlib import Path
from tempfile import TemporaryDirectory

from update import FAILED, blocked, desired, run

WINDOWS = sys.platform == "win32"
MAC = sys.platform == "darwin"
ROOT = Path(__file__).resolve().parent
if WINDOWS:
    BINARY = ROOT / "bin/afakt-worker.exe"
elif MAC:
    BINARY = ROOT / "bin/afakt-worker"
else:
    BINARY = Path.home() / ".local/bin/afakt-worker"
PACKAGE = "ghcr.io/tbhb-dev/afakt-bundle"
IDENTITY = (
    "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
)
LOG = logging.getLogger(__name__)


def download(tag: str, directory: Path) -> Path:
    arch = {"amd64": "amd64", "x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}
    machine = arch[platform.machine().lower()]
    name = f"afakt-{platform.system().lower()}_{machine}.tar.gz"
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
    bundle = directory / name
    run(
        "cosign",
        "verify-blob",
        "--bundle",
        str(bundle) + ".sigstore.json",
        "--certificate-identity",
        IDENTITY,
        "--certificate-oidc-issuer",
        "https://token.actions.githubusercontent.com",
        str(bundle),
    )
    candidate = directory / BINARY.name
    with tarfile.open(bundle, "r:gz") as archive:
        member = archive.getmember(candidate.name)
        if not member.isfile():
            msg = "Worker in release bundle must be a regular file"
            raise ValueError(msg)
        with archive.extractfile(member) as source, candidate.open("xb") as target:
            shutil.copyfileobj(source, target)
    candidate.chmod(0o755)
    if run(str(candidate), "--version") != tag:
        msg = "Verified worker version differs from selected tag"
        raise ValueError(msg)
    return candidate


def windows_pid() -> str:
    """Ask Windows for the numbers, because sc.exe translates its text.

    The service's own account can't look for the process by its path instead: Windows
    hides that from it.
    """
    if sys.platform != "win32":
        return ""
    connect, query_status, running = 1, 4, 4
    api = ctypes.WinDLL("advapi32", use_last_error=True)
    api.OpenSCManagerW.restype = api.OpenServiceW.restype = ctypes.c_void_p
    # Windows closes both handles when this script ends.
    manager = ctypes.c_void_p(api.OpenSCManagerW(None, None, connect))
    worker = ctypes.c_void_p(api.OpenServiceW(manager, "afakt-worker", query_status))
    # SERVICE_STATUS_PROCESS has nine numbers. The state is the second, and the
    # process ID the eighth.
    status = (ctypes.c_uint32 * 9)()
    size = ctypes.c_uint32()
    if not worker or not api.QueryServiceStatusEx(
        worker, 0, status, ctypes.sizeof(status), ctypes.byref(size)
    ):
        raise ctypes.WinError(ctypes.get_last_error())
    return str(status[7]) if status[1] == running else ""


def service(action: str) -> str:
    if WINDOWS:
        if action == "pid":
            return windows_pid()
        command = {
            "stop": "Stop-Service afakt-worker",
            "start": "Start-Service afakt-worker",
        }[action]
        return run(
            "powershell.exe",
            "-NoProfile",
            "-Command",
            "$ErrorActionPreference='Stop'; " + command,
        )
    if MAC:
        target = f"gui/{os.getuid()}/dev.afakt.worker"
        if action == "pid":
            match = re.search(
                r"(?m)^\s*pid = (\d+)$", run("launchctl", "print", target)
            )
            return match[1] if match else ""
        return run("launchctl", "kickstart", "-k", target)
    if action == "pid":
        return run(
            "systemctl",
            "--user",
            "show",
            "--property=MainPID",
            "--value",
            "afakt-worker",
        )
    return run("systemctl", "--user", "restart", "afakt-worker")


def restart() -> None:
    service("start")
    pid = service("pid")
    time.sleep(15)
    if not pid or pid == "0" or pid != service("pid"):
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
        LOG.info("Installing %s", tag)
        replaced = False
        try:
            if WINDOWS:
                service("stop")
            candidate.replace(BINARY)
            replaced = True
            restart()
        except Exception:
            LOG.exception("Worker update failed for %s, restoring previous worker", tag)
            try:
                if replaced:
                    if WINDOWS:
                        service("stop")
                    backup.replace(BINARY)
                if replaced or WINDOWS:
                    restart()
            finally:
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
