# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Read Git output as bytes."""

import os
import subprocess  # nosec B404
lazy from collections.abc import Mapping
lazy from pathlib import Path

GitError = subprocess.CalledProcessError


def git_output(
    root: Path,
    *args: str,
    input_bytes: bytes | None = None,
    env: Mapping[str, str] | None = None,
) -> bytes:
    return subprocess.check_output(  # noqa: S603  # nosec B603, B607
        ["git", *args],  # noqa: S607
        cwd=root,
        input=input_bytes,
        env=None if env is None else {**os.environ, **env},
    )
