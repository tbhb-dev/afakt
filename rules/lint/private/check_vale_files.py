# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Run vale.sh on only the pushed or requested pages, with a filtered baseline.

In a pre-push hook, prek sets PRE_COMMIT_FROM_REF and PRE_COMMIT_TO_REF. The
helper reads the changed pages, config, styles, and baseline directly from the
destination commit into a temporary tree so later edits or staged deletions in
the working tree never hide a new alert. When PRE_COMMIT_FROM_REF is unset,
empty, or all zeros, every tracked file in PRE_COMMIT_TO_REF is checked.

prek runs pre-push hooks for the first ref of a push only; CI's //:vale_test
covers the remaining refs and the full tree.

Without PRE_COMMIT_TO_REF, file arguments are checked using their tracked
working-tree contents. The working tree and index are never modified.
"""

import argparse
import fnmatch
import os
import re
import shutil
import subprocess  # nosec B404
import sys
import tempfile
from pathlib import Path, PurePosixPath
from typing import NamedTuple

from lint.private.git_read import GitError, git_output

# Matches the top-level exclude in .pre-commit-config.yaml.
HOOK_EXCLUDE = re.compile(
    r"""(?x)^(
        \.vale/(Google|write-good|proselint|ai-tells.*)/|
        \.bazel-.*/|
        bazel-.*/|
        tmp/|
        vendor/|
        \.mise/|
        rules/repo/baseline/(files|kinds|visibility|seed)/|
        \.worktrees/|
        (.*/)?(mutants|testdata)/
    )"""
)
BASELINE_LINE = re.compile(r"^[0-9]+ (.+)$")
TEXT_MODE = b"100"


class TreeEntry(NamedTuple):
    """A tracked regular file in a Git commit."""

    mode: bytes
    object_id: bytes
    path: str


class ValeLayout(NamedTuple):
    """Tree-relative Vale configuration paths."""

    config: str
    styles: str
    baseline: str


def is_zero_ref(ref: str) -> bool:
    """Return True when ref consists solely of ASCII zeros."""
    return bool(ref) and set(ref) == {"0"}


def matches_include(path: str, includes: tuple[str, ...]) -> bool:
    """Match bash [[ == ]] semantics against the relative path and basename."""
    name = PurePosixPath(path).name
    return any(
        fnmatch.fnmatchcase(path, pattern) or fnmatch.fnmatchcase(name, pattern)
        for pattern in includes
    )


def select_pages(candidates: list[str], includes: tuple[str, ...]) -> list[str]:
    """Keep unique candidate paths outside HOOK_EXCLUDE that match includes."""
    selected: list[str] = []
    seen: set[str] = set()
    for path in candidates:
        if path in seen or HOOK_EXCLUDE.match(path):
            continue
        if matches_include(path, includes):
            seen.add(path)
            selected.append(path)
    return selected


def filter_baseline(text: str, pages: set[str]) -> str:
    """Keep only baseline lines whose path is in pages."""
    kept: list[str] = []
    for raw_line in text.splitlines():
        line = raw_line.rstrip("\r")
        if not line or line.startswith("#"):
            continue
        match = BASELINE_LINE.match(line)
        if match and match.group(1) in pages:
            kept.append(f"{line}\n")
    return "".join(kept)


def parse_diff_raw_z(data: bytes) -> list[str]:
    """Return non-deletion regular file paths from `git diff --raw -z`."""
    records = data.split(b"\0")[:-1]
    paths: list[str] = []
    for metadata, raw_path in zip(records[0::2], records[1::2], strict=True):
        parts = metadata.split()
        new_mode = parts[1]
        if new_mode.startswith(TEXT_MODE):
            paths.append(os.fsdecode(raw_path))
    return paths


def parse_ls_tree_z(data: bytes) -> list[TreeEntry]:
    """Return regular blob entries from `git ls-tree -r -z`."""
    entries: list[TreeEntry] = []
    for record in data.split(b"\0"):
        if not record:
            continue
        header, raw_path = record.split(b"\t", 1)
        mode, obj_type, object_id = header.split()
        if mode.startswith(TEXT_MODE) and obj_type == b"blob":
            entries.append(TreeEntry(mode, object_id, os.fsdecode(raw_path)))
    return entries


def parse_ls_files_stage_z(data: bytes) -> list[str]:
    """Return unique tracked regular file paths from `git ls-files -s -z`."""
    paths: list[str] = []
    seen: set[str] = set()
    for record in data.split(b"\0"):
        if not record:
            continue
        header, raw_path = record.split(b"\t", 1)
        mode = header.split()[0]
        path = os.fsdecode(raw_path)
        if mode.startswith(TEXT_MODE) and path not in seen:
            seen.add(path)
            paths.append(path)
    return paths


def read_blobs(root: Path, object_ids: list[bytes]) -> dict[bytes, bytes]:
    """Read multiple Git blobs in one `cat-file --batch` call."""
    unique_ids = list(dict.fromkeys(object_ids))
    if not unique_ids:
        return {}
    request = b"\n".join(unique_ids) + b"\n"
    completed = subprocess.run(  # nosec B603, B607
        ["git", "cat-file", "--batch"],  # noqa: S607
        cwd=root,
        input=request,
        capture_output=True,
        check=True,
    )
    payload = completed.stdout
    blobs: dict[bytes, bytes] = {}
    offset = 0
    for requested in unique_ids:
        newline = payload.index(b"\n", offset)
        header = payload[offset:newline]
        offset = newline + 1
        parts = header.split()
        if len(parts) != 3 or parts[1] != b"blob":  # noqa: PLR2004
            oid_text = requested.decode("ascii")
            header_text = header.decode("utf-8", "replace")
            message = (
                f"git cat-file returned unexpected header for {oid_text}: {header_text}"
            )
            raise RuntimeError(message)
        size = int(parts[2])
        blobs[requested] = payload[offset : offset + size]
        offset += size + 1
    return blobs


def _write_bytes(root: Path, rel_path: str, content: bytes) -> None:
    target = root / rel_path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes(content)


def _list_commit_entries(root: Path, ref: str, paths: list[str]) -> list[TreeEntry]:
    raw = git_output(
        root,
        "ls-tree",
        "-r",
        "-z",
        "--full-tree",
        "--end-of-options",
        ref,
        "--",
        *paths,
    )
    return parse_ls_tree_z(raw)


def _list_tracked_paths(root: Path, paths: list[str]) -> list[str]:
    if not paths:
        return []
    raw = git_output(root, "ls-files", "-s", "-z", "--full-name", "--", *paths)
    return parse_ls_files_stage_z(raw)


def _normalize_manual_args(
    root: Path, caller_dir: Path, raw_args: list[str]
) -> list[str]:
    resolved_root = root.resolve()
    normalized: list[str] = []
    for arg in raw_args:
        candidate = Path(arg)
        if not candidate.is_absolute():
            candidate = caller_dir / candidate
        try:
            rel = candidate.resolve().relative_to(resolved_root)
        except ValueError:
            normalized.append(arg)
            continue
        normalized.append(rel.as_posix())
    return normalized


def _pick_from_commit(
    root: Path,
    from_ref: str,
    to_ref: str,
    includes: tuple[str, ...],
) -> list[str]:
    if from_ref and not is_zero_ref(from_ref):
        raw = git_output(
            root,
            "diff",
            "--raw",
            "-z",
            "--no-abbrev",
            "--no-ext-diff",
            "--no-renames",
            "--diff-filter=d",
            "--end-of-options",
            f"{from_ref}...{to_ref}",
            "--",
        )
        candidates = parse_diff_raw_z(raw)
    else:
        raw = git_output(
            root,
            "ls-tree",
            "-r",
            "-z",
            "--full-tree",
            "--end-of-options",
            to_ref,
        )
        candidates = [entry.path for entry in parse_ls_tree_z(raw)]
    return select_pages(candidates, includes)


def _stage_from_commit(
    repo: Path,
    tree: Path,
    to_ref: str,
    pages: list[str],
    layout: ValeLayout,
) -> None:
    meta_paths = [layout.config, layout.styles]
    if layout.baseline:
        meta_paths.append(layout.baseline)
    entries = _list_commit_entries(repo, to_ref, meta_paths + pages)
    by_path: dict[str, TreeEntry] = {}
    for entry in entries:
        if HOOK_EXCLUDE.match(entry.path) and entry.path not in {
            layout.config,
            layout.baseline,
        }:
            continue
        by_path[entry.path] = entry
    blobs = read_blobs(repo, [entry.object_id for entry in by_path.values()])
    for path, entry in by_path.items():
        if path == layout.baseline:
            continue
        _write_bytes(tree, path, blobs[entry.object_id])
    if layout.baseline:
        baseline_text = (
            blobs[by_path[layout.baseline].object_id].decode("utf-8")
            if layout.baseline in by_path
            else ""
        )
        filtered = filter_baseline(baseline_text, set(pages))
        _write_bytes(tree, layout.baseline, filtered.encode("utf-8"))


def _stage_from_worktree(
    repo: Path,
    tree: Path,
    pages: list[str],
    layout: ValeLayout,
) -> None:
    meta_paths = [layout.config, layout.styles]
    if layout.baseline:
        meta_paths.append(layout.baseline)
    tracked = set(_list_tracked_paths(repo, meta_paths + pages))
    for path in sorted(tracked):
        if path == layout.baseline:
            continue
        if HOOK_EXCLUDE.match(path) and path != layout.config:
            continue
        source = repo / path
        if source.is_file():
            _write_bytes(tree, path, source.read_bytes())
    if layout.baseline:
        baseline_file = repo / layout.baseline
        baseline_text = (
            baseline_file.read_text(encoding="utf-8")
            if layout.baseline in tracked and baseline_file.is_file()
            else ""
        )
        filtered = filter_baseline(baseline_text, set(pages))
        _write_bytes(tree, layout.baseline, filtered.encode("utf-8"))


def _seed_cache(
    runfiles: Path,
    cache_home: Path,
    words: str,
    accept: str,
    packages: list[tuple[str, str]],
) -> None:
    vale_cache = cache_home / "vale"
    vale_cache.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(runfiles / words, vale_cache / "words.txt")
    shutil.copyfile(runfiles / accept, vale_cache / "accept.txt")
    for dest, src in packages:
        target = cache_home / dest
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(runfiles / src, target)


def _parse_package(value: str) -> tuple[str, str]:
    dest, sep, src = value.partition("=")
    if not sep or not dest or not src:
        message = f"expected DEST=SRC for --package, got {value!r}"
        raise argparse.ArgumentTypeError(message)
    return dest, src


def parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--runfiles", required=True, type=Path)
    parser.add_argument("--vale-sh", required=True)
    parser.add_argument("--config", required=True)
    parser.add_argument("--styles", default=".vale")
    parser.add_argument("--baseline", default="")
    parser.add_argument("--words", required=True)
    parser.add_argument("--accept", required=True)
    parser.add_argument("--package", action="append", default=[], type=_parse_package)
    parser.add_argument("--include", action="append", default=[])
    parser.add_argument("files", nargs="*")
    return parser.parse_args(argv)


def run_vale(args: argparse.Namespace, repo: Path, caller_dir: Path) -> int:
    includes = tuple(args.include)
    from_ref = os.environ.get("PRE_COMMIT_FROM_REF", "")
    to_ref = os.environ.get("PRE_COMMIT_TO_REF", "")
    if from_ref and not to_ref:
        sys.stderr.write(
            "vale_files: PRE_COMMIT_FROM_REF is set without PRE_COMMIT_TO_REF\n"
        )
        return 2

    if to_ref:
        pages = _pick_from_commit(repo, from_ref, to_ref, includes)
    else:
        normalized = _normalize_manual_args(repo, caller_dir, args.files)
        tracked = _list_tracked_paths(repo, normalized)
        pages = select_pages(tracked, includes)

    with tempfile.TemporaryDirectory(prefix="vale-files-") as scratch_name:
        scratch = Path(scratch_name)
        tree = scratch / "tree"
        test_tmpdir = scratch / "tmp"
        cache_home = scratch / "cache"
        tree.mkdir()
        test_tmpdir.mkdir()
        cache_home.mkdir()

        layout = ValeLayout(
            config=args.config, styles=args.styles, baseline=args.baseline
        )
        if to_ref:
            _stage_from_commit(repo, tree, to_ref, pages, layout)
        else:
            _stage_from_worktree(repo, tree, pages, layout)

        _seed_cache(args.runfiles, cache_home, args.words, args.accept, args.package)

        command = [
            "bash",
            str((args.runfiles / args.vale_sh).resolve()),
            args.config,
            "--allow-empty",
        ]
        if args.baseline:
            command.extend(["--baseline", args.baseline])
        for pattern in includes:
            command.extend(["--include", pattern])

        env = {
            **os.environ,
            "TEST_TMPDIR": str(test_tmpdir),
            "XDG_CACHE_HOME": str(cache_home),
        }
        completed = subprocess.run(command, cwd=tree, env=env, check=False)  # noqa: S603  # nosec B603
        return completed.returncode


def main(argv: list[str] | None = None) -> int:
    args = parse_args(sys.argv[1:] if argv is None else argv)
    repo = Path(os.environ.get("BUILD_WORKSPACE_DIRECTORY", "."))
    caller_dir = Path(os.environ.get("BUILD_WORKING_DIRECTORY", str(repo)))
    try:
        return run_vale(args, repo, caller_dir)
    except (GitError, OSError, RuntimeError, UnicodeDecodeError) as error:
        sys.stderr.write(f"vale_files: FAIL: {error}\n")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
