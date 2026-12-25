# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard against commits with the files that //:vale_sync installs."""

import subprocess
from pathlib import Path


def test_git_ignores_synced_files() -> None:
    """After a sync, git lists nothing new under .vale/."""
    # The target installs the packages before pytest starts, into a copy of its files.
    assert any(Path(".vale/config/scripts").iterdir())
    assert any(Path(".vale/config/templates").iterdir())
    subprocess.run(["git", "init", "--quiet"], check=True)
    untracked = subprocess.run(
        ["git", "ls-files", "--others", "--exclude-standard", ".vale"],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    assert not untracked
