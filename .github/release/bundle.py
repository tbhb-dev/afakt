#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Pack one reproducible archive of a release's host programs for each platform."""

import gzip
import sys
import tarfile
from pathlib import Path

PLATFORMS = ("linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64")
PROGRAMS = ("afakt", "afakt-server", "afakt-worker", "afakt-workload", "afaktup")
# Other projects' files in a platform's bundle: the name there, the path below the
# binaries, and the mode. build.sh puts them there.
ADDITIONAL = {
    "linux_amd64": (
        (
            "cloud-hypervisor",
            "cloud-hypervisor/cloud-hypervisor-linux_amd64",
            0o755,
        ),
        *(
            (name, f"cloud-hypervisor/{name}", 0o644)
            for name in (
                "cloud-hypervisor-LICENSE-Apache-2.0",
                "cloud-hypervisor-LICENSE-BSD-3-Clause",
                "cloud-hypervisor-LICENSE-COPYRIGHT",
            )
        ),
    )
}


def pack(binaries: Path, license_file: Path, destination: Path) -> None:
    destination.mkdir(parents=True, exist_ok=True)
    for platform in PLATFORMS:
        suffix = ".exe" if platform.startswith("windows") else ""
        members = {"LICENSE": (license_file, 0o644)}
        for name in PROGRAMS:
            source = binaries / name / f"{name}-{platform}{suffix}"
            members[name + suffix] = (source, 0o755)
        for name, path, mode in ADDITIONAL.get(platform, ()):
            members[name] = (binaries / path, mode)
        target = destination / f"afakt-{platform}.tar.gz"
        # No file name or time in the gzip header. TarInfo defaults the time
        # and owners to zero and the owner names to nothing.
        with (
            target.open("wb") as raw,
            gzip.GzipFile(
                filename="", mode="wb", fileobj=raw, mtime=0, compresslevel=6
            ) as zipped,
            tarfile.open(
                fileobj=zipped, mode="w", format=tarfile.USTAR_FORMAT
            ) as archive,
        ):
            for name, (source, mode) in sorted(members.items()):
                info = tarfile.TarInfo(name)
                info.size, info.mode = source.stat().st_size, mode
                with source.open("rb") as content:
                    archive.addfile(info, content)


if __name__ == "__main__":
    pack(*map(Path, sys.argv[1:]))
