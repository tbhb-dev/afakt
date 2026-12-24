# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

import os
import shutil
import subprocess
from pathlib import Path

import pytest

EXCLUDED_VALE_DIRS = frozenset(
    {
        "Google",
        "ai-tells",
        "ai-tells-experimental",
        "proselint",
        "write-good",
    }
)
GIT_ENV = {
    "GIT_AUTHOR_NAME": "Test Author",
    "GIT_AUTHOR_EMAIL": "test@example.invalid",
    "GIT_COMMITTER_NAME": "Test Author",
    "GIT_COMMITTER_EMAIL": "test@example.invalid",
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
}
CLEAN_PAGE = "# Clean page\n\nThis page describes one task.\n"
ALERT_PAGE = "# Alert page\n\nThis page is very clear.\n"
MORE_ALERTS_PAGE = (
    "# Alert page\n\nThis page is very clear.\n\nThe output is very small.\n"
)
ALERT_COUNT = 3
MORE_ALERT_COUNT = 6


def _fake_github_token() -> str:
    prefix = "gh" + "p_"
    chunk = "aB3" + "dE6" + "gH9" + "jK2"
    return prefix + chunk * 3


def _tool_path(name: str) -> Path:
    found = shutil.which(name)
    assert found is not None, f"{name} not found on PATH"
    return Path(found)


def _runfiles_dir() -> Path:
    return Path(os.environ["TEST_SRCDIR"]) / "_main"


def _git(repo: Path, *args: str, env: dict[str, str] | None = None) -> str:
    run_env = {**os.environ, **GIT_ENV, **(env or {})}
    completed = subprocess.run(
        ["git", *args],
        cwd=repo,
        env=run_env,
        check=True,
        capture_output=True,
        text=True,
    )
    return completed.stdout.strip()


def _commit(repo: Path, message: str) -> str:
    _git(repo, "add", "-A")
    _git(repo, "commit", "-q", "-m", message)
    return _git(repo, "rev-parse", "HEAD")


def _write(repo: Path, rel_path: str, content: str) -> Path:
    path = repo / rel_path
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")
    return path


def _make_mise_stub(bin_dir: Path, runfiles: Path) -> None:
    targets = {
        "//:gitleaks_history": _tool_path("gitleaks_history.sh"),
        "@afakt_rules//lint:gitleaks_text": _tool_path("gitleaks_text.sh"),
        "//:vale_files": _tool_path("vale_files.sh"),
    }
    cases = "\n".join(f'  "{label}") exe="{exe}" ;;' for label, exe in targets.items())
    stub = bin_dir / "mise"
    stub.write_text(
        f"""#!/usr/bin/env bash
set -euo pipefail
if [[ $# -lt 4 || $1 != exec || $2 != -- || $3 != bazelisk || $4 != run ]]; then
  echo "unexpected mise invocation: $*" >&2
  exit 99
fi
target=$5
shift 5
case "$target" in
{cases}
  *)
    echo "unexpected bazelisk run target: $target" >&2
    exit 99
    ;;
esac
if [[ $# -gt 0 && $1 == -- ]]; then
  shift
fi
workspace=$(git rev-parse --show-toplevel)
cd "{runfiles}"
BUILD_WORKSPACE_DIRECTORY="$workspace" exec "$exe" "$@"
""",
        encoding="utf-8",
    )
    stub.chmod(0o755)


def _copy_vale_dir(src: Path, dst: Path) -> None:
    for item in src.rglob("*"):
        rel = item.relative_to(src)
        if rel.parts and rel.parts[0] in EXCLUDED_VALE_DIRS:
            continue
        target = dst / rel
        if item.is_dir():
            target.mkdir(parents=True, exist_ok=True)
        else:
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(item, target)


def _copy_repo_configs(repo: Path, alerts_text: str) -> None:
    for name in (".pre-commit-config.yaml", ".gitleaks.toml", ".vale.ini"):
        shutil.copyfile(name, repo / name)
    _copy_vale_dir(Path(".vale"), repo / ".vale")
    _write(repo, ".vale/alerts.txt", alerts_text)


@pytest.fixture
def hook_repo(tmp_path: Path) -> tuple[Path, dict[str, str]]:
    repo = tmp_path / "repo"
    repo.mkdir()
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    prek_home = tmp_path / "prek-home"
    prek_home.mkdir()
    _make_mise_stub(bin_dir, _runfiles_dir())
    _copy_repo_configs(
        repo,
        f"# Test alerts\n{ALERT_COUNT} listed.md\n1 outside.md\n",
    )
    _write(repo, "clean.md", CLEAN_PAGE)
    _write(repo, "listed.md", ALERT_PAGE)
    _write(repo, "outside.md", ALERT_PAGE)
    _git(repo, "init", "-q", "-b", "main")
    _commit(repo, "feat: initial fixture")
    env = {
        **os.environ,
        **GIT_ENV,
        "PATH": f"{bin_dir}{os.pathsep}{os.environ['PATH']}",
        "PREK_HOME": str(prek_home),
    }
    return repo, env


def _run_prek(
    repo: Path,
    env: dict[str, str],
    hook_id: str,
    *extra_args: str,
) -> tuple[int, str]:
    completed = subprocess.run(
        [str(_tool_path("prek")), "run", "-v", hook_id, *extra_args],
        cwd=repo,
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    return completed.returncode, completed.stdout + completed.stderr


def _run_vale_hook(
    repo: Path,
    env: dict[str, str],
    from_ref: str = "HEAD~1",
    to_ref: str = "HEAD",
) -> tuple[int, str]:
    return _run_prek(
        repo,
        env,
        "vale",
        "--hook-stage",
        "pre-push",
        "--from-ref",
        from_ref,
        "--to-ref",
        to_ref,
    )


def test_gitleaks_staged_refuses_token_and_passes_clean(
    hook_repo: tuple[Path, dict[str, str]],
) -> None:
    repo, env = hook_repo
    _write(repo, "clean.txt", "nothing secret here\n")
    _git(repo, "add", "clean.txt")
    code, output = _run_prek(repo, env, "gitleaks")
    assert code == 0, output

    _write(repo, "secret.txt", f"token={_fake_github_token()}\n")
    _git(repo, "add", "secret.txt")
    code, output = _run_prek(repo, env, "gitleaks")
    assert code != 0, output
    assert "github-pat" in output


def test_gitleaks_commit_msg_refuses_token(
    hook_repo: tuple[Path, dict[str, str]], tmp_path: Path
) -> None:
    repo, env = hook_repo
    msg = tmp_path / "COMMIT_EDITMSG"
    msg.write_text(f"feat: note {_fake_github_token()}\n", encoding="utf-8")
    code, output = _run_prek(
        repo,
        env,
        "gitleaks-commit-msg",
        "--hook-stage",
        "commit-msg",
        "--commit-msg-filename",
        str(msg),
    )
    assert code != 0, output
    assert "github-pat" in output


def test_vale_refuses_unlisted_page_and_checks_pushed_commit(
    hook_repo: tuple[Path, dict[str, str]],
) -> None:
    repo, env = hook_repo
    _write(repo, "new.md", ALERT_PAGE)
    _commit(repo, "docs: add alert page")

    code, output = _run_vale_hook(repo, env)
    assert code != 0, output
    assert "new.md" in output
    assert "outside.md" not in output

    # Restoring and staging the earlier clean content still refuses the pushed alert.
    _write(repo, "new.md", CLEAN_PAGE)
    _git(repo, "add", "new.md")
    code, output = _run_vale_hook(repo, env)
    assert code != 0, output
    assert "new.md" in output

    # Staging deletion afterwards still refuses the pushed alert.
    (repo / "new.md").unlink()
    _git(repo, "rm", "-q", "new.md")
    code, output = _run_vale_hook(repo, env)
    assert code != 0, output
    assert "new.md" in output

    # Pushing an un-checked-out commit still checks that commit.
    base = _git(repo, "rev-parse", "HEAD~1")
    pushed = _git(repo, "rev-parse", "HEAD")
    _git(repo, "checkout", "-q", "-b", "other", base)
    _write(repo, "other.md", CLEAN_PAGE)
    _commit(repo, "docs: clean branch")
    code, output = _run_vale_hook(repo, env, from_ref=base, to_ref=pushed)
    assert code != 0, output
    assert "new.md" in output


def test_vale_baseline_same_more_fewer_zero_and_outside(
    hook_repo: tuple[Path, dict[str, str]],
) -> None:
    repo, env = hook_repo
    # Same count passes and does not mention outside.md.
    _write(repo, "listed.md", ALERT_PAGE + "\nMore text.\n")
    _commit(repo, "docs: same count")
    code, output = _run_vale_hook(repo, env)
    assert code == 0, output
    assert "outside.md" not in output
    assert f"vale: {ALERT_COUNT} alerts in 1 files" in output

    # More alerts fail.
    _write(repo, "listed.md", MORE_ALERTS_PAGE)
    _commit(repo, "docs: extra alert")
    code, output = _run_vale_hook(repo, env)
    assert code != 0, output
    assert (
        f"listed.md has {MORE_ALERT_COUNT} alerts, and the baseline says {ALERT_COUNT}"
        in output
    )
    assert "outside.md" not in output

    # Fewer alerts than listed passes with replacement guidance.
    _write(
        repo,
        ".vale/alerts.txt",
        f"# Test alerts\n{MORE_ALERT_COUNT} listed.md\n1 outside.md\n",
    )
    _write(repo, "listed.md", ALERT_PAGE)
    _commit(repo, "docs: fewer alerts")
    code, output = _run_vale_hook(repo, env)
    assert code == 0, output
    assert f"Its line can change to: {ALERT_COUNT} listed.md" in output
    assert "outside.md" not in output

    # Reduced to zero alerts passes with removal guidance.
    _write(repo, "listed.md", CLEAN_PAGE)
    _commit(repo, "docs: zero alerts")
    code, output = _run_vale_hook(repo, env)
    assert code == 0, output
    assert "Its line can go." in output
    assert "outside.md" not in output


def test_vale_other_yaml_prints_no_page_and_requirement_alert_fails(
    hook_repo: tuple[Path, dict[str, str]],
) -> None:
    repo, env = hook_repo
    _write(repo, "other.yaml", "key: value\n")
    _commit(repo, "chore: other yaml")
    code, output = _run_vale_hook(repo, env)
    assert code == 0, output
    assert "no page to check" in output
    assert "outside.md" not in output

    _write(
        repo,
        "docs/src/requirements/sample.yaml",
        (
            "type: Requirement\n"
            "x-afakt-id: 01example\n"
            "x-afakt-ears:\n"
            "  system: supervisor\n"
            "  shall: stay very clear\n"
        ),
    )
    _commit(repo, "docs: requirement with alert")
    code, output = _run_vale_hook(repo, env)
    assert code != 0, output
    assert "docs/src/requirements/sample.yaml" in output
    assert "outside.md" not in output
