# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Retry policy, failure reasons, and provider usage-limit detection."""

import re
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    import threading

MAX_ATTEMPTS = 2
RETRY_LAUNCH_CODES = {3, 200, 201}
RETRY_INTERVAL = 30
RETRY_WINDOW = 600
EXIT_REASONS = {
    124: "timeout (exit 124)",
    137: "lost run (exit 137)",
    75: "unreachable host (exit 75)",
}
TOOL_USED = "the run used a tool"
LIMIT_PATTERNS = (
    ("claude", re.compile(r"You've hit your[^\n·]*limit\s*·\s*resets\s+([^\n]+)")),
    (
        "claude",
        re.compile(r"\blimit:\s*[^()\n]+\(resets\s+((?:[^()\n]|\([^()\n]*\))+)\)"),
    ),
    ("codex", re.compile(r"You've hit your usage limit")),
    (
        "agy",
        re.compile(
            r"error:\s*[^\n,]+quota reached,\s*resets\s+(in\s+[^\n]+)", re.IGNORECASE
        ),
    ),
)
RESETS_PATTERN = re.compile(r"\bresets\s+([^\n]+)", re.IGNORECASE)


def find_limit(*texts: str) -> str | None:
    for text in texts:
        for provider, pattern in LIMIT_PATTERNS:
            if match := pattern.search(text):
                if match.groups():
                    reset = match.group(1).strip()
                    return f"{provider} usage limit reached (resets {reset})"
                return f"{provider} usage limit reached"
    return None


def failure_reason(code: int, log_out: str, verb: str) -> str:
    if TOOL_USED in log_out:
        return TOOL_USED
    return EXIT_REASONS.get(code, f"{verb} exited {code}")


def launch_error(folder: str, harness: str, code: int, err: str) -> str:
    if match := RESETS_PATTERN.search(err):
        return f"{harness} usage limit reached (resets {match.group(1).strip()})"
    return f"{folder}: launch exited {code}"


def pause(stop: threading.Event, seconds: float) -> bool:
    return stop.wait(seconds)
