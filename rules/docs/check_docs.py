# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Validate arc42 Markdown pages against schemas/docs.cue."""

import argparse
import json
import os
import re
import shutil
import subprocess  # nosec B404
import sys
import tempfile
from pathlib import Path
from typing import cast

import yaml

SCHEMA = Path(__file__).resolve().parent / "schemas" / "docs.cue"
FM_RE = re.compile(r"\A---\n(.*?)\n---[ \t]*(?:\n|$)", re.DOTALL)
FENCE_RE = re.compile(r"^(`{3,}|~{3,})")
INLINE_RE = re.compile(r"(`+)(?!`)(.*?)(?<!`)\1(?!`)", re.DOTALL)
SEC_RE = re.compile(r"^(0[1-9]|1[0-2])-[a-z0-9]+(?:-[a-z0-9]+)*\.md$")
ARC42_SECTIONS = frozenset(range(1, 13))


def _strip_code(text: str) -> str:
    out: list[str] = []
    fence: str | None = None
    for line in text.splitlines():
        m = FENCE_RE.match(line.lstrip())
        if fence is None and m:
            fence = m.group(1)
            out.append("")
        elif fence is not None and line.lstrip().startswith(fence[0] * len(fence)):
            fence = None
            out.append("")
        else:
            out.append("" if fence is not None else INLINE_RE.sub("", line))
    return "\n".join(out)


def _split_fm(text: str) -> tuple[dict[str, object] | None, str, str | None]:
    m = FM_RE.match(text)
    if m is None:
        return None, text, None
    try:
        loaded = yaml.safe_load(m.group(1))
    except yaml.YAMLError as exc:
        return None, text[m.end() :], f"invalid YAML frontmatter: {exc}"
    if not isinstance(loaded, dict):
        return None, text[m.end() :], "frontmatter must be a YAML mapping"
    raw = cast("dict[object, object]", loaded)
    return {str(k): v for k, v in raw.items()}, text[m.end() :], None


def _title(body: str) -> str:
    lines = _strip_code(body).splitlines()
    return next((x[2:].strip() for x in lines if x.startswith("# ")), "")


def _cue_vet(data: dict[str, object], *, req_cue: bool) -> str | None:
    cue = shutil.which("cue")
    if cue is None:
        return "cue binary not found on PATH" if req_cue else None
    env = {
        **os.environ,
        "CUE_CACHE_DIR": os.environ.get("CUE_CACHE_DIR", tempfile.gettempdir()),
    }
    with tempfile.TemporaryDirectory() as d:
        tmp = Path(d) / "p.json"
        tmp.write_text(json.dumps(data, default=str), encoding="utf-8")
        cmd = [cue, "vet", "-c", "-d", "#Arc42Page", str(SCHEMA), str(tmp)]
        p = subprocess.run(cmd, capture_output=True, text=True, env=env, check=False)  # nosec B603  # noqa: S603
    if p.returncode:
        return f"CUE #Arc42Page failed: {p.stderr.strip() or p.stdout.strip()}"
    return None


def _check_page(root: Path, page: Path, *, req_cue: bool) -> list[str]:
    rel = str(page.relative_to(root))
    fm, body, err = _split_fm(page.read_text(encoding="utf-8"))
    if err:
        return [f"{rel}: {err}"]
    title = _title(body)
    body_txt = "\n".join(x for x in body.splitlines() if not x.startswith("# ")).strip()
    data: dict[str, object] = {"title": title, "body": body_txt}
    if fm is not None:
        data["frontmatter"] = fm
    errs: list[str] = []
    if sm := SEC_RE.match(page.name):
        num = int(sm.group(1))
        data["section"] = num
        if not re.match(rf"^{num}(?:\.|\s|$)", title):
            errs.append(f"{rel}: H1 '{title}' must start with section {num}")
    if cue_err := _cue_vet(data, req_cue=req_cue):
        errs.append(f"{rel}: {cue_err}")
    return errs


def check_tree(
    root: Path,
    *,
    required_sections: frozenset[int] = ARC42_SECTIONS,
    req_cue: bool = False,
) -> list[str]:
    """Validate all arc42 Markdown pages under root.

    Optional sections are still checked when present.
    """
    pages = sorted(p for p in root.rglob("*.md") if p.is_file())
    if not pages:
        return ["no Markdown files found"]
    errs: list[str] = []
    seen: set[int] = set()
    for page in pages:
        if page.name in {"README.md", "index.md"}:
            continue
        if sm := SEC_RE.match(page.name):
            seen.add(int(sm.group(1)))
        errs.extend(_check_page(root, page, req_cue=req_cue))
    missing = sorted(required_sections - seen)
    return [*errs, *(f"missing arc42 section {n:02d}-*.md" for n in missing)]


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument(
        "--require-all-sections",
        dest="all_sec",
        action=argparse.BooleanOptionalAction,
        default=True,
    )
    ap.add_argument("--require-cue", action="store_true")
    ap.add_argument(
        "--optional-section",
        action="append",
        type=int,
        choices=sorted(ARC42_SECTIONS),
        default=[],
    )
    ap.add_argument("root", nargs="?", default=".")
    a = ap.parse_args(argv)
    errs = check_tree(
        Path(a.root),
        required_sections=ARC42_SECTIONS.difference(a.optional_section)
        if a.all_sec
        else frozenset(),
        req_cue=a.require_cue,
    )
    for e in errs:
        sys.stderr.write(f"{e}\n")
    return 1 if errs else 0


if __name__ == "__main__":
    raise SystemExit(main())
