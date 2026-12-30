# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""TEMPORARY, to measure tbhb-dev/afakt#2618: print what profile.sh gathered."""

import collections
import gzip
import json
import re
import sys
from pathlib import Path

Span = tuple[float, float, str]
Call = tuple[float, float, str, str, str, str]
LONG_PROFILE = 8
SAMPLE_COLUMNS = 7
STEP = 5


def say(line: str) -> None:
    """Print one line."""
    sys.stdout.write(line + "\n")


def union(spans: list[Span]) -> float:
    """Return the seconds with at least one of the spans open."""
    total, last = 0.0, 0.0
    for start, stop, _ in sorted(spans):
        total += max(0.0, stop - max(start, last))
        last = max(last, stop)
    return total


def read_calls(folder: Path) -> list[Call]:
    """Return each call of Bazel, in order."""
    calls = []
    for line in (folder / "calls.tsv").read_text().splitlines():
        ident, start, stop, status, rc, args = line.split("\t", 5)
        calls.append((float(start), float(stop), ident, status, rc, args))
    return sorted(calls)


def counters(events: list[dict]) -> None:
    """Print the profile's counters."""
    found = collections.defaultdict(list)
    for e in events:
        if e.get("ph") == "C":
            found[e["name"]] += [float(v) for v in e.get("args", {}).values()]
    for name, values in sorted(found.items()):
        if any(values):
            mean = sum(values) / len(values)
            say(
                f"    counter {name}: mean {mean:.2f}, max {max(values):.2f},"
                f" sum {sum(values):.0f}"
            )


def fetched(fetches: list[Span]) -> None:
    """Print the repositories that took longest."""
    seen = collections.defaultdict(list)
    for span in fetches:
        seen[span[2]].append(span)
    say(
        f"    fetches: {len(seen)} repositories, {union(fetches):.1f} s with one or"
        f" more running, last ends at {max(f[1] for f in fetches):.1f} s"
    )
    for name, spans in sorted(seen.items(), key=lambda item: -union(item[1]))[:30]:
        if union(spans) >= 1:
            say(
                f"      {union(spans):6.1f} s from {min(s[0] for s in spans):6.1f}"
                f" to {max(s[1] for s in spans):6.1f}  {name}"
            )


def timeline(top: float, fetches: list[Span], packages: list[Span]) -> None:
    """Print what ran in each few seconds of a long call."""
    say("    timeline: second, packages created, fetches running, longest of them")
    for low in range(0, int(top) + 1, STEP):
        high = low + STEP
        running = [f for f in fetches if f[0] < high and f[1] > low]
        running.sort(key=lambda f: max(f[0], low) - min(f[1], low + STEP))
        names = list(dict.fromkeys(f[2] for f in running))
        made = sum(1 for p in packages if low <= p[1] < high)
        say(f"      {low:4d} {made:5d} {len(names):4d}  {', '.join(names[:3])}")


def profile(path: Path) -> None:
    """Print one call's profile."""
    try:
        with gzip.open(path) as file:
            events = json.load(file)["traceEvents"]
    except (OSError, ValueError) as error:
        say(f"    no profile: {error}")
        return
    spans = [e for e in events if e.get("ph") in ("X", "i")]
    by_cat = collections.defaultdict(list)
    for e in spans:
        at = e["ts"] / 1e6
        by_cat[e.get("cat")].append((at, at + e.get("dur", 0) / 1e6, e["name"]))
    top = max((s[1] for found in by_cat.values() for s in found), default=0.0)
    marks = sorted(by_cat["build phase marker"])
    ends = [m[0] for m in marks[1:]] + [top]
    say(
        f"    profile: {top:.1f} s; phases: "
        + ", ".join(
            f"{m[2]} {end - m[0]:.1f}" for m, end in zip(marks, ends, strict=False)
        )
    )
    fetches = by_cat["Fetching repository"]
    packages = by_cat["package creation"]
    if packages:
        say(
            f"    packages created: {len(packages)}, busy {union(packages):.1f} s,"
            f" last ends at {max(p[1] for p in packages):.1f} s"
        )
    counters(events)
    for kind in ("minor GC", "major GC"):
        found = [c for c in by_cat["gc notification"] if c[2] == kind]
        if found:
            say(f"    {kind}: {len(found)}, {sum(c[1] - c[0] for c in found):.1f} s")
    if fetches:
        fetched(fetches)
    if top >= LONG_PROFILE:
        timeline(top, fetches, packages)


def machine(folder: Path, begin: float, hertz: int, calls: list[Call]) -> None:
    """Print how busy the machine was in each ten seconds."""
    lines = (folder / "samples.tsv").read_text().splitlines()
    rows = [[float(p) for p in line.split()] for line in lines]
    rows = [row for row in rows if len(row) == SAMPLE_COLUMNS]
    say(
        "--- the machine: second, busy processors, waiting for disk (processors),"
        " stalled on cpu %, io %, memory %, unpack processes, call"
    )
    previous = rows[0] if rows else []
    for row in rows[STEP::STEP]:
        seconds = row[0] - previous[0]
        number = next(
            (n for n, c in enumerate(calls, 1) if c[0] <= row[0] <= c[1]), "-"
        )
        busy = (row[4] - previous[4]) / hertz / seconds
        waiting = (row[5] - previous[5]) / hertz / seconds
        stalls = "".join(
            f" {(row[i] - previous[i]) / 1e4 / seconds:5.0f}" for i in (1, 2, 3)
        )
        say(
            f"      {row[0] - begin:5.0f} {busy:5.1f} {waiting:5.1f}{stalls}"
            f" {row[6]:3.0f}  {number}"
        )
        previous = row


def main() -> None:
    """Print the report for the folder, between the script's two times."""
    folder = Path(sys.argv[1])
    begin, end, hertz = float(sys.argv[2]), float(sys.argv[3]), int(sys.argv[4])
    calls = read_calls(folder)
    say(f"--- the script: {end - begin:.1f} s, {len(calls)} calls of bazel")
    last = begin
    for number, (start, stop, ident, status, rc, args) in enumerate(calls, 1):
        say(
            f"\n=== call {number}: at {start - begin:.1f} s, {stop - start:.1f} s"
            f" wall, status {status}, {start - last:.1f} s since the last call,"
            f" caches set: {rc}"
        )
        say(f"    {args}")
        last = stop
        for line in (folder / f"{ident}.err").read_text(errors="replace").split("\n"):
            if re.search(r"discard|Analyzed|has changed", line):
                plain = re.sub(r"\x1b\[[0-9;]*[A-Za-z]|\r", "", line)
                say(f"    stderr: {plain.strip()[:200]}")
        profile(folder / f"{ident}.profile.gz")
    ran = union([(c[0], c[1], "") for c in calls])
    say(
        f"\n--- between and after the calls: {end - last:.1f} s after the last one;"
        f" bazel ran {ran:.1f} s of {end - begin:.1f} s"
    )
    machine(folder, begin, hertz, calls)


main()
