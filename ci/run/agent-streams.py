#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Compare the stored copy of agent output with the complete streams.

The evidence folder has a folder for each start of a workload:

    START/complete/stdout and stderr     each whole stream
    START/stored/NNNNN.stdout or .stderr  the stored copy's parts, in name order

compare counts and hashes each stream, and finds its longest line. It reads no event,
and prints names, counts, hashes, and offsets, but no byte of a stream. It exits with 0
if each stored stream has every byte and each limit holds, and otherwise with 1.
"""

import argparse
import hashlib
import sys
from pathlib import Path
from typing import NoReturn, TextIO, override

STREAMS = ("stdout", "stderr")


class UsageError(Exception):
    """The command line isn't one."""


class Parser(argparse.ArgumentParser):
    @override
    def error(self, message: str) -> NoReturn:
        raise UsageError(message)


def difference(complete: bytes, stored: bytes) -> int | None:
    """Return the offset of the first byte that the stored copy lacks or changes."""
    if complete == stored:
        return None
    pairs = enumerate(zip(complete, stored, strict=False))
    return next((at for at, (a, b) in pairs if a != b), min(len(complete), len(stored)))


def compare_start(start: Path, limits: argparse.Namespace, out: TextIO) -> list[str]:
    """Report one start's streams, and return what's wrong with them."""
    parts = sorted((start / "stored").iterdir())
    for part in parts:
        if part.suffix.removeprefix(".") not in STREAMS:
            msg = f"{start.name}: {part.name} isn't a part of a stream"
            raise ValueError(msg)

    findings = []
    total = 0
    for stream in STREAMS:
        name = f"{start.name}/{stream}"
        complete = (start / "complete" / stream).read_bytes()
        stored = b"".join(p.read_bytes() for p in parts if p.suffix == f".{stream}")
        total += len(complete)
        out.write(
            f"{name} complete_bytes={len(complete)}"
            f" complete_sha256={hashlib.sha256(complete).hexdigest()}"
            f" stored_bytes={len(stored)}"
            f" stored_sha256={hashlib.sha256(stored).hexdigest()}"
            f" longest_line={max(map(len, complete.split(b'\n')))}\n"
        )
        if (at := difference(complete, stored)) is not None:
            findings.append(f"{name}: the stored copy differs from byte {at}")
        if len(complete) > limits.stream_limit:
            findings.append(f"{name}: over the stream limit of {limits.stream_limit}")

    out.write(f"{start.name} bytes={total} parts={len(parts)}\n")
    if total > limits.start_limit:
        findings.append(f"{start.name}: over the start limit of {limits.start_limit}")
    if len(parts) > limits.parts:
        findings.append(f"{start.name}: over the limit of {limits.parts} parts")
    return findings


def compare(args: argparse.Namespace, out: TextIO) -> list[str]:
    starts = sorted(path for path in args.evidence.iterdir() if path.is_dir())
    if not starts:
        msg = f"{args.evidence} has no start"
        raise ValueError(msg)
    return [found for start in starts for found in compare_start(start, args, out)]


def parse(argv: list[str]) -> argparse.Namespace:
    parser = Parser(
        prog="agent-streams.py",
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    commands = parser.add_subparsers(required=True, parser_class=Parser)
    command = commands.add_parser("compare", help="compare the two copies")
    command.add_argument(
        "--evidence", type=Path, required=True, help="folder of starts"
    )
    for option, text in (
        ("--stream-limit", "most bytes of one stream"),
        ("--start-limit", "most bytes of all streams of one start"),
        ("--parts", "most parts of one start"),
    ):
        command.add_argument(option, type=int, required=True, help=text)
    return parser.parse_args(argv)


def main(argv: list[str], out: TextIO, err: TextIO) -> int:
    try:
        findings = compare(parse(argv), out)
    except UsageError as failure:
        err.write(f"error: usage: {failure}\n")
        return 1
    except (OSError, ValueError) as failure:
        err.write(f"error: evidence-unreadable: {failure}\n")
        return 1

    out.writelines(f"FAIL {finding}\n" for finding in findings)
    if findings:
        err.write(f"error: comparison-failed: {len(findings)} findings\n")
        return 1
    out.write("Each stored stream is complete, and within the limits.\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:], sys.stdout, sys.stderr))
