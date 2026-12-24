# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# ruff: noqa: INP001
"""Run vale.sh on only the pushed or requested pages, with a filtered baseline.

In a pre-push hook, prek sets PRE_COMMIT_FROM_REF and PRE_COMMIT_TO_REF. The
helper reads the changed pages, config, styles, and baseline from the
destination commit into a temporary tree so later edits or staged deletions
never hide a new alert. When PRE_COMMIT_FROM_REF is unset, empty, or all zeros,
every tracked file in PRE_COMMIT_TO_REF is checked.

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

from lint.private.git_read import GitError, git_output

HOOK_EXCLUDE = re.compile(
    r"(?x)^(\.vale/(Google|write-good|proselint|ai-tells.*)/|\.bazel-.*/|bazel-.*/"
    r"|tmp/|vendor/|\.mise/|rules/repo/baseline/(files|kinds|visibility|seed)/"
    r"|\.worktrees/|(.*/)?(mutants|testdata)/)"
)
BASELINE_LINE = re.compile(r"^[0-9]+ (.+)$")
TEXT_MODE = b"100"


def is_zero_ref(ref: str) -> bool:
    return bool(ref) and set(ref) == {"0"}


def select_pages(candidates: list[str], includes: tuple[str, ...]) -> list[str]:
    selected: list[str] = []
    seen: set[str] = set()
    for path in candidates:
        if path in seen or HOOK_EXCLUDE.match(path):
            continue
        name = PurePosixPath(path).name
        if any(
            fnmatch.fnmatchcase(path, p) or fnmatch.fnmatchcase(name, p)
            for p in includes
        ):
            seen.add(path)
            selected.append(path)
    return selected


def filter_baseline(text: str, pages: set[str]) -> str:
    kept: list[str] = []
    for raw in text.splitlines():
        line = raw.rstrip("\r")
        if line and not line.startswith("#"):
            match = BASELINE_LINE.match(line)
            if match and match.group(1) in pages:
                kept.append(f"{line}\n")
    return "".join(kept)


def _write_bytes(root: Path, rel_path: str, content: bytes) -> None:
    target = root / rel_path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes(content)


def _blob_entries(raw: bytes) -> list[tuple[bytes, str]]:
    out: list[tuple[bytes, str]] = []
    for rec in raw.split(b"\0"):
        if not rec:
            continue
        header, path = rec.split(b"\t", 1)
        mode, kind, oid = header.split()
        if mode.startswith(TEXT_MODE) and kind == b"blob":
            out.append((oid, os.fsdecode(path)))
    return out


def _tracked_paths(root: Path, paths: list[str]) -> list[str]:
    if not paths:
        return []
    raw = git_output(root, "ls-files", "-s", "-z", "--full-name", "--", *paths)
    found: dict[str, None] = {}
    for rec in raw.split(b"\0"):
        if rec:
            header, raw_path = rec.split(b"\t", 1)
            if header.split()[0].startswith(TEXT_MODE):
                found[os.fsdecode(raw_path)] = None
    return list(found)


def _pick_commit_pages(
    repo: Path, from_ref: str, to_ref: str, includes: tuple[str, ...]
) -> list[str]:
    if from_ref and not is_zero_ref(from_ref):
        raw = git_output(
            repo, "diff", "--raw", "-z", "--no-abbrev", "--no-ext-diff",
            "--no-renames", "--diff-filter=d", "--end-of-options",
            f"{from_ref}...{to_ref}", "--",
        )  # fmt: skip
        recs = raw.split(b"\0")[:-1]
        candidates = [
            os.fsdecode(path)
            for meta, path in zip(recs[0::2], recs[1::2], strict=True)
            if meta.split()[1].startswith(TEXT_MODE)
        ]
    else:
        raw = git_output(
            repo, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", to_ref
        )
        candidates = [path for _, path in _blob_entries(raw)]
    return select_pages(candidates, includes)


def _stage_tree(
    repo: Path, tree: Path, to_ref: str, pages: list[str], args: argparse.Namespace
) -> None:
    config, styles, baseline = args.config, args.styles, args.baseline
    meta = [config, styles, *([baseline] if baseline else [])]
    if to_ref:
        raw = git_output(
            repo, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options",
            to_ref, "--", *meta, *pages,
        )  # fmt: skip
        entries = {
            p: oid
            for oid, p in _blob_entries(raw)
            if not HOOK_EXCLUDE.match(p) or p in {config, baseline}
        }
        for path, oid in entries.items():
            if path != baseline:
                data = git_output(repo, "cat-file", "blob", oid.decode("ascii"))
                _write_bytes(tree, path, data)
        base_bytes = (
            git_output(repo, "cat-file", "blob", entries[baseline].decode("ascii"))
            if baseline in entries
            else b""
        )
        base_text = base_bytes.decode("utf-8")
    else:
        tracked = set(_tracked_paths(repo, meta + pages))
        for path in sorted(tracked):
            if path != baseline and (not HOOK_EXCLUDE.match(path) or path == config):
                src = repo / path
                if src.is_file():
                    _write_bytes(tree, path, src.read_bytes())
        baseline_path = repo / baseline
        base_text = (
            baseline_path.read_text(encoding="utf-8")
            if baseline and baseline in tracked and baseline_path.is_file()
            else ""
        )
    if baseline:
        _write_bytes(tree, baseline, filter_baseline(base_text, set(pages)).encode())


def _parse_package(value: str) -> tuple[str, str]:
    dest, sep, src = value.partition("=")
    if not sep or not dest or not src:
        msg = f"expected DEST=SRC, got {value!r}"
        raise argparse.ArgumentTypeError(msg)
    return dest, src


def parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("--vale-sh", "--config", "--words", "--accept"):
        parser.add_argument(flag, required=True)
    parser.add_argument("--runfiles", required=True, type=Path)
    parser.add_argument("--styles", default=".vale")
    parser.add_argument("--baseline", default="")
    parser.add_argument("--package", action="append", default=[], type=_parse_package)
    parser.add_argument("--include", action="append", default=[])
    parser.add_argument("files", nargs="*")
    return parser.parse_args(argv)


def _rel_args(repo: Path, caller: Path, raw: list[str]) -> list[str]:
    root = repo.resolve()
    out: list[str] = []
    for arg in raw:
        cand = Path(arg) if Path(arg).is_absolute() else caller / arg
        try:
            out.append((cand.parent.resolve() / cand.name).relative_to(root).as_posix())
        except ValueError:
            out.append(arg)
    return out


def run_vale(args: argparse.Namespace, repo: Path, caller: Path) -> int:
    includes = tuple(args.include)
    from_ref = os.environ.get("PRE_COMMIT_FROM_REF", "")
    to_ref = os.environ.get("PRE_COMMIT_TO_REF", "")
    if from_ref and not to_ref:
        sys.stderr.write("vale_files: PRE_COMMIT_FROM_REF without PRE_COMMIT_TO_REF\n")
        return 2
    pages = (
        _pick_commit_pages(repo, from_ref, to_ref, includes)
        if to_ref
        else select_pages(
            _tracked_paths(repo, _rel_args(repo, caller, args.files)), includes
        )
    )
    with tempfile.TemporaryDirectory(prefix="vale-files-") as scratch:
        root = Path(scratch)
        tree, tmp, cache = root / "tree", root / "tmp", root / "cache"
        for d in (tree, tmp, cache / "vale"):
            d.mkdir(parents=True)
        _stage_tree(repo, tree, to_ref, pages, args)
        shutil.copyfile(args.runfiles / args.words, cache / "vale/words.txt")
        shutil.copyfile(args.runfiles / args.accept, cache / "vale/accept.txt")
        for dest, src in args.package:
            (cache / dest).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(args.runfiles / src, cache / dest)
        cmd = [
            "bash",
            str((args.runfiles / args.vale_sh).resolve()),
            args.config,
            "--allow-empty",
            *(("--baseline", args.baseline) if args.baseline else ()),
            *(item for p in includes for item in ("--include", p)),
        ]
        env = {**os.environ, "TEST_TMPDIR": str(tmp), "XDG_CACHE_HOME": str(cache)}
        return subprocess.run(cmd, cwd=tree, env=env, check=False).returncode  # noqa: S603  # nosec B603


def main(argv: list[str] | None = None) -> int:
    args = parse_args(sys.argv[1:] if argv is None else argv)
    repo = Path(os.environ.get("BUILD_WORKSPACE_DIRECTORY", "."))
    caller = Path(os.environ.get("BUILD_WORKING_DIRECTORY", str(repo)))
    try:
        return run_vale(args, repo, caller)
    except (GitError, OSError, RuntimeError, UnicodeDecodeError) as error:
        sys.stderr.write(f"vale_files: FAIL: {error}\n")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
