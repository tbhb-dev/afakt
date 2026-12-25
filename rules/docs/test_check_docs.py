# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Unit tests for the arc42_docs checker."""

from types import SimpleNamespace
from typing import TYPE_CHECKING

from docs import check_docs

if TYPE_CHECKING:
    from pathlib import Path

    import pytest


def _w(root: Path, rel: str, text: str) -> None:
    p = root / rel
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(text, encoding="utf-8")


def test_arc42(tmp_path: Path) -> None:
    good = tmp_path / "good"
    for i in range(1, 13):
        _w(good, f"{i:02d}-s.md", f"# {i}. S\n[Design](../../docs/d.md)\n")
    _w(good, "12-s.md", "```md\n# Fake\n```\n# 12. S\nBody.\n")
    _w(good, "appendix-a.md", "---\ntitle: A\n---\n# A\nBody.\n")
    _w(good, "README.md", "# Arch\n[S1](01-s.md)\n")
    assert check_docs.check_tree(good) == []

    bad = tmp_path / "bad"
    _w(bad, "01-intro.md", "# 2. Wrong\nBody.\n")
    _w(bad, "bad.md", "---\n: [\n---\n# Bad\n")
    _w(bad, "non_map.md", "---\n- x\n---\n# L\n")
    bad_errs = check_docs.check_tree(bad)
    for m in ("section 1", "invalid YAML", "YAML mapping", "missing arc42 section 02"):
        assert any(m in e for e in bad_errs)


def test_optional_arc42_section(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    for i in range(1, 12):
        _w(tmp_path, f"{i:02d}-s.md", f"# {i}. S\nBody.\n")

    assert check_docs.check_tree(tmp_path) == [
        "missing arc42 section 12-*.md",
    ]
    args = ["--optional-section=12", str(tmp_path)]
    assert check_docs.main(args) == 0

    (tmp_path / "07-s.md").unlink()
    assert check_docs.main(args) == 1
    assert capsys.readouterr().err == "missing arc42 section 07-*.md\n"
    _w(tmp_path, "07-s.md", "# 7. S\nBody.\n")

    _w(tmp_path, "12-s.md", "# 11. Wrong\nBody.\n")
    assert check_docs.main(args) == 1
    assert (
        capsys.readouterr().err
        == "12-s.md: H1 '11. Wrong' must start with section 12\n"
    )


def test_cue_vet_and_main(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    def _no_cue(_n: str) -> None:
        return None

    def _has_cue(_n: str) -> str:
        return "/usr/bin/cue"

    def _ok(*_a: object, **_k: object) -> SimpleNamespace:
        return SimpleNamespace(returncode=0, stderr="", stdout="")

    def _bad(*_a: object, **_k: object) -> SimpleNamespace:
        return SimpleNamespace(returncode=1, stderr="bad field", stdout="")

    def _errs() -> list[str]:
        return check_docs.check_tree(
            tmp_path, required_sections=frozenset(), req_cue=True
        )

    assert _errs() == ["no Markdown files found"]
    _w(tmp_path, "01-intro.md", "# 1. Intro\nBody.\n")
    monkeypatch.setattr(check_docs.shutil, "which", _no_cue)
    assert any("cue binary" in e for e in _errs())
    monkeypatch.setattr(check_docs.shutil, "which", _has_cue)
    monkeypatch.setattr(check_docs.subprocess, "run", _bad)
    assert any("bad field" in e for e in _errs())
    monkeypatch.setattr(check_docs.subprocess, "run", _ok)
    assert _errs() == []
    assert check_docs.main(["--no-require-all-sections", str(tmp_path)]) == 0
    assert check_docs.main([str(tmp_path)]) == 1
