# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words servicecheck

import asyncio
import os
import signal
import sys
import tempfile
from pathlib import Path

import pytest
lazy from pytest_mock import MockerFixture

from lint.preflight import preflight

HEAD, TREE, BASE = "a" * 40, "b" * 40, "c" * 40
OTHER_BASE = "f" * 40
LIVE_STAGES = ("gitleaks-text", "agent-capacity-vulnerabilities")
RUN_ENV = "AFAKT_AGENT_RUN"
PR_SIZE_TARGET = "//cmd/af"


@pytest.fixture(autouse=True)
def outside_agent_run(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv(RUN_ENV, raising=False)


@pytest.fixture
def workspace(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> Path:
    monkeypatch.chdir(tmp_path)
    monkeypatch.delenv("BUILD_WORKSPACE_DIRECTORY", raising=False)
    monkeypatch.delenv("PYTHONSAFEPATH", raising=False)
    mocker.patch.dict(vars(tempfile), tempdir=str(tmp_path))
    return tmp_path


def test_checks_for_changed_paths() -> None:
    always = preflight.checks_for([], has_draft=False)
    expected = (
        "actionlint agent-capacity-images agent-capacity-vulnerabilities "
        "commit-subjects design-report gazelle "
        "metrics-vulnerabilities gitleaks-history lint-baselines "
        "module-tidy pr-size prose pyrefly-cli"
    )
    assert set(always) == set(expected.split())
    paths = ["factory/cli/src/afakt/command.py", "README.md"]
    assert preflight.checks_for(paths, has_draft=True) == (
        "cli-coverage",
        "gitleaks-text",
        *always,
    )


def test_type_checks_follow_changed_packages() -> None:
    always = preflight.checks_for([], has_draft=False)
    assert "pyrefly-cli" in always
    assert preflight.FIXED_COMMANDS["pyrefly-cli"][-1] == "//factory/cli:pyrefly_test"
    paths = ["lib/telemetry/src/x.py", "lib/ansible/y.py", "lib/other/z.py"]
    assert preflight.checks_for(paths, has_draft=False) == (
        "pyrefly-ansible",
        "pyrefly-telemetry",
        *always,
    )


def test_summary_for_mixed_results() -> None:
    assert preflight.summary([("gazelle", True), ("prose", False)], "origin/main") == (
        "PASS gazelle  bazelisk run //:preflight -- --check gazelle origin/main\n"
        "FAIL prose  bazelisk run //:preflight -- --check prose origin/main"
    )


def test_main_keeps_report(
    workspace: Path,
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
) -> None:
    async def fake_check(
        _name: str, _: preflight.Revisions, scratch: Path, **_kwargs: object
    ) -> None:
        (scratch / "design-report.md").write_text("report\n", encoding="utf-8")

    mocker.patch.dict(vars(sys), argv=["preflight", "--check", "design-report"])
    mocker.patch.object(preflight, "git", autospec=True, return_value="")
    mocker.patch.object(preflight, "check", autospec=True, side_effect=fake_check)

    assert asyncio.run(preflight.main()) == 0

    (report,) = workspace.glob("preflight-*/design-report.md")
    assert report.read_text(encoding="utf-8") == "report\n"
    assert str(report.parent) in capsys.readouterr().out


@pytest.mark.parametrize(
    "case",
    ["pass", "fail", "single", "dirty", "became-dirty", "moved", "unchanged"],
)
def test_main_records_full_runs_at_a_clean_head(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture, case: str
) -> None:
    head, tree, base = "a" * 40, "b" * 40, "c" * 40
    status = ("status", "--porcelain", "--untracked-files=no")
    replies: dict[tuple[str, ...], str] = {
        status: " M tracked" if case == "dirty" else "",
        ("rev-parse", "HEAD"): head,
        ("rev-parse", "--verify", "--end-of-options", "stack^{commit}"): base,
        ("merge-base", base, head): head if case == "unchanged" else base,
        (
            "rev-parse",
            "--verify",
            "--symbolic-full-name",
            "--end-of-options",
            "stack",
        ): "refs/heads/stack",
        ("diff", "--name-only", "-z", "--no-renames", base, head): "tracked\0",
        ("diff", "--name-only", "-z", "--no-renames", head, head): "",
        ("rev-parse", "--git-common-dir"): ".git",
        ("rev-parse", f"{head}^{{tree}}"): tree,
    }

    async def fake_git(*args: str) -> str:
        return replies[args]

    async def fake_check(
        name: str, _: preflight.Revisions, _scratch: Path, **_kwargs: object
    ) -> None:
        if case == "moved":
            replies["rev-parse", "HEAD"] = "d" * 40
        if case == "became-dirty":
            replies[status] = " M tracked"
        if case == "fail" and name in {"gazelle", "prose"}:
            raise preflight.CheckError(name)

    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(tmp_path))
    monkeypatch.chdir(tmp_path)
    mocker.patch.dict(vars(tempfile), tempdir=str(tmp_path))
    opts = ["--check", "gazelle"] if case == "single" else []
    mocker.patch.dict(vars(sys), argv=["preflight", "stack", *opts])
    mocker.patch.object(preflight, "git", autospec=True, side_effect=fake_git)
    mocker.patch.object(preflight, "check", autospec=True, side_effect=fake_check)
    (tmp_path / ".git").mkdir()
    record = tmp_path / ".git" / "afakt-preflight" / head

    if case == "dirty":
        with pytest.raises(SystemExit) as error:
            asyncio.run(preflight.main())
        assert error.value.code == 2
    else:
        assert asyncio.run(preflight.main()) == (case == "fail")

    expected = {
        "pass": (record, f"tree {tree}\nbase {base}\nresult pass\n"),
        "fail": (record, f"tree {tree}\nbase {base}\nresult fail gazelle prose\n"),
        "single": (
            record.parent / f"{head}.stages",
            f"base {base} merge-base {base}\ngazelle PASS\n",
        ),
    }
    if case in expected:
        path, text = expected[case]
        assert path.read_text() == text
        assert record.exists() is (case != "single")
    else:
        assert not record.parent.exists()


def _setup_fake_repo(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
) -> tuple[Path, dict[tuple[str, ...], str]]:
    replies: dict[tuple[str, ...], str] = {
        ("status", "--porcelain", "--untracked-files=no"): "",
        ("rev-parse", "HEAD"): HEAD,
        ("rev-parse", "--verify", "--end-of-options", "stack^{commit}"): BASE,
        ("merge-base", BASE, HEAD): BASE,
        (
            "rev-parse",
            "--verify",
            "--symbolic-full-name",
            "--end-of-options",
            "stack",
        ): "refs/heads/stack",
        ("diff", "--name-only", "-z", "--no-renames", BASE, HEAD): "tracked\0",
        ("rev-parse", "--git-common-dir"): ".git",
        ("rev-parse", f"{HEAD}^{{tree}}"): TREE,
    }

    async def fake_git(*args: str) -> str:
        return replies[args]

    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(tmp_path))
    monkeypatch.chdir(tmp_path)
    mocker.patch.dict(vars(tempfile), tempdir=str(tmp_path))
    mocker.patch.object(preflight, "git", autospec=True, side_effect=fake_git)
    (tmp_path / ".git").mkdir(exist_ok=True)
    return tmp_path / ".git" / "afakt-preflight", replies


def _argv(mocker: MockerFixture, *args: str) -> None:
    mocker.patch.dict(vars(sys), argv=["preflight", "stack", *args])


def _record_ran(mocker: MockerFixture, fail: set[str] | None = None) -> list[str]:
    ran: list[str] = []

    async def fake_check(
        name: str, _: preflight.Revisions, _scratch: Path, **_kwargs: object
    ) -> None:
        ran.append(name)
        if fail and name in fail:
            raise preflight.CheckError(name)

    mocker.patch.object(preflight, "check", autospec=True, side_effect=fake_check)
    return ran


def test_single_check_records_pass_and_clears_on_failure(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    failing = {"gazelle"}
    _record_ran(mocker, failing)
    stages = records / f"{HEAD}.stages"

    # A failing stage with no prior pass writes nothing.
    _argv(mocker, "--check", "gazelle")
    assert asyncio.run(preflight.main()) == 1
    assert not records.exists()

    # Passing stages append PASS lines under the current head and base.
    failing.clear()
    for name in ("gazelle", "prose"):
        _argv(mocker, "--check", name)
        assert asyncio.run(preflight.main()) == 0
    assert stages.read_text(encoding="utf-8") == (
        f"base {BASE} merge-base {BASE}\ngazelle PASS\nprose PASS\n"
    )
    assert not (records / HEAD).exists()

    # A failing stage removes only its own earlier PASS line.
    failing.add("gazelle")
    _argv(mocker, "--check", "gazelle")
    assert asyncio.run(preflight.main()) == 1
    assert stages.read_text(encoding="utf-8") == (
        f"base {BASE} merge-base {BASE}\nprose PASS\n"
    )

    # Removing the final PASS line removes the stage file.
    failing.add("prose")
    _argv(mocker, "--check", "prose")
    assert asyncio.run(preflight.main()) == 1
    assert not stages.exists()


def test_bare_call_in_an_agent_run_refuses_before_any_stage(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _setup_fake_repo(tmp_path, monkeypatch, mocker)
    ran = _record_ran(mocker)
    monkeypatch.setenv(RUN_ENV, "1")
    _argv(mocker)

    assert asyncio.run(preflight.main()) == 1

    captured = capsys.readouterr()
    assert ran == []
    assert captured.out == ""
    assert captured.err == (f"{preflight.RUN_REFUSAL}\n")


def test_bare_call_outside_an_agent_run_selects_stages(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    _setup_fake_repo(tmp_path, monkeypatch, mocker)
    ran = _record_ran(mocker)
    _argv(mocker)

    assert asyncio.run(preflight.main()) == 0

    assert ran == list(preflight.checks_for(["tracked"], has_draft=False))


def test_single_stage_in_an_agent_run_still_runs(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    _setup_fake_repo(tmp_path, monkeypatch, mocker)
    ran = _record_ran(mocker)
    monkeypatch.setenv(RUN_ENV, "1")
    _argv(mocker, "--check", "gazelle")

    assert asyncio.run(preflight.main()) == 0

    assert ran == ["gazelle"]


def test_full_run_skips_earlier_passed_stages(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    ran = _record_ran(mocker)
    for name in ("gazelle", "prose"):
        _argv(mocker, "--check", name)
        assert asyncio.run(preflight.main()) == 0
    ran.clear()
    capsys.readouterr()

    _argv(mocker)
    assert asyncio.run(preflight.main()) == 0

    captured = capsys.readouterr()
    selected = preflight.checks_for(["tracked"], has_draft=False)
    assert ran == [name for name in selected if name not in {"gazelle", "prose"}]
    assert "Skipping gazelle: passed earlier at this head\n" in captured.err
    assert "Skipping prose: passed earlier at this head\n" in captured.err
    assert "PASS gazelle  bazelisk run //:preflight -- --check gazelle stack" in (
        captured.out
    )
    assert "PASS prose  bazelisk run //:preflight -- --check prose stack" in (
        captured.out
    )
    assert (records / HEAD).read_text(encoding="utf-8") == (
        f"tree {TREE}\nbase {BASE}\nresult pass\n"
    )


@pytest.mark.parametrize("mismatch", ["head", "merge-base"])
def test_full_run_ignores_pass_lines_from_other_head_or_base(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
    mismatch: str,
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    records.mkdir(parents=True)
    if mismatch == "head":
        (records / f"{'e' * 40}.stages").write_text(
            f"base {BASE} merge-base {BASE}\ngazelle PASS\n", encoding="utf-8"
        )
    else:
        (records / f"{HEAD}.stages").write_text(
            f"base {BASE} merge-base {OTHER_BASE}\ngazelle PASS\n", encoding="utf-8"
        )
    ran = _record_ran(mocker)

    _argv(mocker)
    assert asyncio.run(preflight.main()) == 0

    assert ran == list(preflight.checks_for(["tracked"], has_draft=False))
    assert "Skipping" not in capsys.readouterr().err


def test_stage_record_for_another_merge_base_is_rewritten(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    records.mkdir(parents=True)
    stages = records / f"{HEAD}.stages"
    stages.write_text(
        f"base {BASE} merge-base {OTHER_BASE}\ngazelle PASS\n", encoding="utf-8"
    )
    _record_ran(mocker)

    _argv(mocker, "--check", "prose")
    assert asyncio.run(preflight.main()) == 0

    assert stages.read_text(encoding="utf-8") == (
        f"base {BASE} merge-base {BASE}\nprose PASS\n"
    )


def test_full_run_rechecks_pr_size_when_the_base_tip_moves(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, replies = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    ran = _record_ran(mocker)
    _argv(mocker, "--check", "pr-size")
    assert asyncio.run(preflight.main()) == 0
    assert ran == ["pr-size"]
    ran.clear()

    replies["rev-parse", "--verify", "--end-of-options", "stack^{commit}"] = OTHER_BASE
    replies["merge-base", OTHER_BASE, HEAD] = BASE
    _argv(mocker)
    assert asyncio.run(preflight.main()) == 0

    assert "pr-size" in ran
    stages = records / f"{HEAD}.stages"
    assert stages.read_text(encoding="utf-8").splitlines()[0] == (
        f"base {OTHER_BASE} merge-base {BASE}"
    )


@pytest.mark.parametrize("stage", LIVE_STAGES)
def test_live_stages_are_never_recorded_or_skipped(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture, stage: str
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    (tmp_path / ".github").mkdir()
    (tmp_path / ".github" / "PULL_REQUEST_DRAFT.md").write_text("draft\n")
    records.mkdir(parents=True)
    stages = records / f"{HEAD}.stages"
    stages.write_text(
        f"base {BASE} merge-base {BASE}\ngazelle PASS\n{stage} PASS\n", encoding="utf-8"
    )
    ran = _record_ran(mocker)

    _argv(mocker)
    assert asyncio.run(preflight.main()) == 0

    assert stage in ran
    assert "gazelle" not in ran
    assert stage not in stages.read_text(encoding="utf-8")
    assert (records / HEAD).exists()

    # A single-stage run neither records the stage nor the aggregate pass.
    (records / HEAD).unlink()
    _argv(mocker, "--check", stage)
    assert asyncio.run(preflight.main()) == 0
    assert stage not in stages.read_text(encoding="utf-8")
    assert not (records / HEAD).exists()


def test_changed_draft_is_scanned_again(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    _setup_fake_repo(tmp_path, monkeypatch, mocker)
    draft = tmp_path / ".github" / "PULL_REQUEST_DRAFT.md"
    draft.parent.mkdir()
    draft.write_text("clean\n", encoding="utf-8")
    ran = _record_ran(mocker)

    _argv(mocker)
    assert asyncio.run(preflight.main()) == 0
    draft.write_text("changed after the pass\n", encoding="utf-8")
    assert asyncio.run(preflight.main()) == 0

    assert ran.count("gitleaks-text") == 2


def test_piecewise_checks_never_write_full_record(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    _record_ran(mocker)
    selected = preflight.checks_for(["tracked"], has_draft=False)

    for stage in selected:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0

    assert not (records / HEAD).exists()
    recorded = (records / f"{HEAD}.stages").read_text(encoding="utf-8")
    assert recorded.splitlines()[0] == f"base {BASE} merge-base {BASE}"
    assert "agent-capacity-vulnerabilities" not in recorded


def test_failed_stage_after_skipped_ones_records_fail(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    records.mkdir(parents=True)
    (records / f"{HEAD}.stages").write_text(
        f"base {BASE} merge-base {BASE}\ngazelle PASS\n", encoding="utf-8"
    )
    ran = _record_ran(mocker, {"prose"})

    _argv(mocker)
    assert asyncio.run(preflight.main()) == 1

    assert "gazelle" not in ran
    assert "prose" in ran
    assert (records / HEAD).read_text(encoding="utf-8") == (
        f"tree {TREE}\nbase {BASE}\nresult fail prose\n"
    )
    assert "prose PASS" not in (records / f"{HEAD}.stages").read_text(encoding="utf-8")


def test_unselected_stage_and_unchanged_head_are_unchanged(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _, replies = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    ran = _record_ran(mocker)

    # An unselected stage (gitleaks-text without a draft) is not part of a full run.
    _argv(mocker, "--check", "gitleaks-text")
    assert asyncio.run(preflight.main()) == 0
    ran.clear()
    capsys.readouterr()

    _argv(mocker)
    assert asyncio.run(preflight.main()) == 0
    captured = capsys.readouterr()
    assert "gitleaks-text" not in ran
    assert "gitleaks-text" not in captured.err
    assert "gitleaks-text" not in captured.out

    # Base equal to head writes no stage or full record under --check either.
    other_records = tmp_path / "unchanged" / ".git" / "afakt-preflight"
    (tmp_path / "unchanged" / ".git").mkdir(parents=True)
    replies["merge-base", BASE, HEAD] = HEAD
    replies["diff", "--name-only", "-z", "--no-renames", HEAD, HEAD] = ""
    replies["rev-parse", "--git-common-dir"] = str(tmp_path / "unchanged" / ".git")
    _argv(mocker, "--check", "gazelle")
    assert asyncio.run(preflight.main()) == 0
    assert not other_records.exists()


def drive_main(
    mocker: MockerFixture,
    argv: list[str],
    *,
    changed_path: str = "ops/templates/a.j2",
) -> list[str]:
    """Run main over one changed path and return the checks it ran."""
    ran: list[str] = []
    now = [100.0]
    seconds = {"cli-coverage": 40.0}

    async def fake_git(*args: str) -> str:
        return f"{changed_path}\0" if args[0] == "diff" else ""

    async def fake_check(name: str, *_args: object) -> None:
        ran.append(name)
        now[0] += seconds.get(name, 1.0)

    mocker.patch.dict(vars(sys), argv=["preflight", *argv])
    mocker.patch.object(preflight, "git", autospec=True, side_effect=fake_git)
    mocker.patch.object(preflight, "check", autospec=True, side_effect=fake_check)
    mocker.patch.object(preflight, "clock", autospec=True, side_effect=lambda: now[0])
    assert asyncio.run(preflight.main()) == 0
    return ran


@pytest.mark.parametrize(
    ("changed_path", "coverage"),
    [
        ("factory/cli/BUILD.bazel", True),
        ("factory/cli/src/afakt/command.py", True),
        ("ops/templates/a.j2", False),
    ],
)
@pytest.mark.usefixtures("workspace")
def test_full_run_covers_the_cli_only_when_it_changed(
    mocker: MockerFixture, changed_path: str, *, coverage: bool
) -> None:
    ran = drive_main(mocker, [], changed_path=changed_path)

    assert ("cli-coverage" in ran) is coverage


@pytest.mark.usefixtures("workspace")
def test_explicit_check_skips_cli_coverage_outside_factory_cli(
    mocker: MockerFixture, capsys: pytest.CaptureFixture[str]
) -> None:
    ran = drive_main(mocker, ["--check", "cli-coverage"])

    captured = capsys.readouterr()
    assert ran == []
    assert "SKIP cli-coverage  bazelisk run //:preflight -- --check" in captured.out
    assert "Skipping cli-coverage: no CLI test affected" in captured.err


@pytest.mark.usefixtures("workspace")
def test_stage_lines_and_final_line(
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
) -> None:
    drive_main(mocker, [], changed_path="factory/cli/src/afakt/command.py")

    lines = capsys.readouterr().err.splitlines()
    assert "Running cli-coverage" in lines
    assert "Finished cli-coverage in 40 s (PASS)" in lines
    assert "Finished prose in 1 s (PASS)" in lines
    assert lines[-1].startswith("Preflight finished in ")
    assert lines[-1].endswith(" s: pass")


@pytest.mark.parametrize("name", ["UV_PYTHON", "UV_PYTHON_DOWNLOADS"])
@pytest.mark.usefixtures("workspace")
def test_nested_calls_do_not_inherit_the_launcher_interpreter(
    mocker: MockerFixture, monkeypatch: pytest.MonkeyPatch, name: str
) -> None:
    monkeypatch.setenv(name, "launcher")

    drive_main(mocker, ["--check", "gazelle"])

    assert name not in os.environ


@pytest.mark.usefixtures("workspace")
def test_failed_stage_is_reported_with_its_time(
    mocker: MockerFixture,
    capsys: pytest.CaptureFixture[str],
) -> None:
    now = [0.0]

    async def fake_check(
        _name: str, _: preflight.Revisions, _scratch: Path, **_kwargs: object
    ) -> None:
        now[0] += 12.4
        raise preflight.CheckError

    mocker.patch.dict(vars(sys), argv=["preflight", "--check", "prose"])
    mocker.patch.object(preflight, "git", autospec=True, return_value="")
    mocker.patch.object(preflight, "check", autospec=True, side_effect=fake_check)
    mocker.patch.object(preflight, "clock", autospec=True, side_effect=lambda: now[0])

    assert asyncio.run(preflight.main()) == 1

    lines = capsys.readouterr().err.splitlines()
    assert "Finished prose in 12 s (FAIL)" in lines
    assert lines[-1] == "Preflight finished in 12 s: fail"


@pytest.mark.parametrize(
    ("results", "expected"),
    [
        ([("gazelle", True), ("cli-coverage", None)], "pass"),
        ([("gazelle", False), ("cli-coverage", None)], "fail gazelle"),
        ([("cli-coverage", False), ("prose", True)], "fail cli-coverage"),
    ],
)
def test_record_result_counts_a_skipped_stage_as_passed(
    tmp_path: Path,
    mocker: MockerFixture,
    results: list[tuple[str, preflight.Outcome]],
    expected: str,
) -> None:
    head, tree, base = "a" * 40, "b" * 40, "c" * 40
    replies: dict[tuple[str, ...], str] = {
        ("rev-parse", "HEAD"): head,
        ("status", "--porcelain", "--untracked-files=no"): "",
        ("rev-parse", "--git-common-dir"): str(tmp_path),
        ("rev-parse", f"{head}^{{tree}}"): tree,
    }

    async def fake_git(*args: str) -> str:
        return replies[args]

    mocker.patch.object(preflight, "git", autospec=True, side_effect=fake_git)

    asyncio.run(
        preflight.record_result(preflight.Revisions("b", base, head, "main"), results)
    )

    record = tmp_path / "afakt-preflight" / head
    assert record.read_text() == f"tree {tree}\nbase {base}\nresult {expected}\n"


def _configure_single_check(mocker: MockerFixture, check_name: str) -> None:
    mocker.patch.dict(vars(sys), argv=["preflight", "--check", check_name])
    mocker.patch.object(preflight, "git", autospec=True, return_value="")


def _outcome_error(outcome: str) -> BaseException | None:
    errors: dict[str, BaseException] = {
        "fail": preflight.CheckError(outcome),
        "timeout": TimeoutError(),
        "cancel": asyncio.CancelledError(),
        "interrupt": KeyboardInterrupt(),
    }
    return errors.get(outcome)


def test_pr_size_measures_with_the_server_of_the_workspace(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    calls: list[tuple[tuple[object, ...], dict[str, object]]] = []

    async def fake_run(*command: object, **kwargs: object) -> bytes:
        calls.append((command, kwargs))
        return b""

    mocker.patch.object(preflight, "run", autospec=True, side_effect=fake_run)
    revisions = preflight.Revisions("base-sha", "merge-sha", "head-sha", "origin/main")

    asyncio.run(preflight.check("pr-size", revisions, tmp_path))

    ((command, kwargs),) = calls
    assert command[:3] == preflight.BAZEL_RUN
    assert command[-4:] == ("pr", "size", "base-sha", "head-sha")
    assert not kwargs


def test_gitleaks_history_scans_only_the_branch(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    calls: list[tuple[tuple[object, ...], object]] = []

    async def fake_run(
        *command: object, env: dict[str, str] | None = None, **_kwargs: object
    ) -> bytes:
        calls.append((command, env and env.get("GITLEAKS_HISTORY_RANGE")))
        return b""

    mocker.patch.object(preflight, "run", autospec=True, side_effect=fake_run)
    revisions = preflight.Revisions("base-sha", "merge-sha", "head-sha", "origin/main")

    asyncio.run(preflight.check("gitleaks-history", revisions, tmp_path))

    command = (*preflight.BAZEL_RUN, "//:gitleaks_history")
    assert calls == [(command, "merge-sha..head-sha")]


@pytest.mark.usefixtures("workspace")
def test_sigterm_removes_the_base_checkout_before_exit(
    mocker: MockerFixture,
) -> None:
    _configure_single_check(mocker, "design-report")
    commands: list[tuple[object, ...]] = []

    async def fake_run(*command: object, **_kwargs: object) -> bytes:
        commands.append(command)
        if command[: len(preflight.BAZEL_TEST)] == preflight.BAZEL_TEST:
            loop = asyncio.get_running_loop()
            loop.call_later(0.02, os.kill, os.getpid(), signal.SIGTERM)
            await asyncio.sleep(5)
        return b""

    mocker.patch.object(preflight, "run", autospec=True, side_effect=fake_run)
    previous = signal.signal(signal.SIGTERM, signal.default_int_handler)
    try:
        with pytest.raises(KeyboardInterrupt):
            asyncio.run(preflight.main())
    finally:
        signal.signal(signal.SIGTERM, previous)

    assert commands[-1][:4] == ("git", "worktree", "remove", "--force")


REVISIONS = preflight.Revisions("base-sha", "merge-sha", "head-sha", "origin/main")


def _record_commands(mocker: MockerFixture) -> list[tuple[object, ...]]:
    commands: list[tuple[object, ...]] = []

    async def fake_run(*command: object, **_kwargs: object) -> bytes:
        commands.append(command)
        return b""

    mocker.patch.object(preflight, "run", autospec=True, side_effect=fake_run)
    return commands


def test_commit_subjects_rejects_bad_subject_in_range(
    workspace: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
    capfd: pytest.CaptureFixture[str],
) -> None:
    monkeypatch.setenv("BUILD_WORKSPACE_DIRECTORY", str(workspace))
    monkeypatch.setenv("GIT_CONFIG_NOSYSTEM", "1")
    monkeypatch.setenv("GIT_CONFIG_GLOBAL", os.devnull)
    monkeypatch.setenv("GIT_TEMPLATE_DIR", "")
    git = preflight.git
    asyncio.run(git("init", "-q", "-b", "main"))
    asyncio.run(git("config", "user.name", "Test User"))
    asyncio.run(git("config", "user.email", "test@example.com"))
    commit = ("commit", "--allow-empty", "-qm")
    asyncio.run(git(*commit, "fixture base"))
    merge_base = asyncio.run(git("rev-parse", "HEAD"))
    asyncio.run(git(*commit, "chore: advance main"))
    asyncio.run(git("switch", "-qc", "topic", merge_base))
    asyncio.run(git(*commit, "fixup! adjust the fixture"))
    bad = asyncio.run(git("rev-parse", "HEAD"))
    asyncio.run(git(*commit, "fix: correct the fixture"))
    head = asyncio.run(git("rev-parse", "HEAD"))

    run = preflight.run
    runfiles = Path(os.environ["TEST_SRCDIR"]) / os.environ["TEST_WORKSPACE"]

    async def run_checker(*command: str, capture: bool = False) -> bytes:
        if command[0] == "git":
            return await run(*command, capture=capture)
        assert command == (
            *preflight.BAZEL_RUN,
            "@afakt_rules//lint:commit_messages",
            "--",
            merge_base,
            head,
        )
        return await run("commit_messages.sh", merge_base, head, cwd=runfiles)

    mocker.patch.object(preflight, "run", autospec=True, side_effect=run_checker)
    mocker.patch.dict(
        vars(sys), argv=["preflight", "--check", "commit-subjects", "main"]
    )

    assert asyncio.run(preflight.main()) == 1
    output = capfd.readouterr()
    assert "FAIL commit-subjects" in output.out
    assert f"commit_messages: FAIL: {bad} fixup!" in output.err
    assert "commit_messages: 1 of 2 commits failed." in output.err


def test_module_tidy_runs_tidy_then_diffs_the_module_files(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    commands = _record_commands(mocker)

    asyncio.run(preflight.check("module-tidy", REVISIONS, tmp_path))

    assert commands == [
        ("bazelisk", "mod", "tidy"),
        ("git", "diff", "--exit-code", "--", "MODULE.bazel", "MODULE.bazel.lock"),
    ]


def test_prose_runs_root_tests(tmp_path: Path, mocker: MockerFixture) -> None:
    commands = _record_commands(mocker)
    asyncio.run(preflight.check("prose", REVISIONS, tmp_path))
    assert commands == [
        (
            *preflight.BAZEL_TEST,
            "//:vale_test",
            "//:rumdl_test",
            "//:markdown_wrap_test",
            "//:cspell_test",
        )
    ]


def test_design_report_writes_the_report_into_the_scratch_directory(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    events: list[tuple[object, ...]] = []
    envs: list[object] = []

    async def fake_run(*command: object, **kwargs: object) -> bytes:
        events.append(command)
        envs.append(kwargs.get("env"))
        return b"report\n" if kwargs.get("capture") else b""

    mocker.patch.object(preflight, "run", autospec=True, side_effect=fake_run)
    # A draft in the real checkout must not change this report command.
    monkeypatch.chdir(tmp_path)

    asyncio.run(preflight.check("design-report", REVISIONS, tmp_path))

    target = "@afakt_rules//lint/private/design_report"
    tested = next(c for c in events if c[:3] == preflight.BAZEL_TEST)
    runs = [c for c in events if c[:3] == preflight.BAZEL_RUN]
    *collected, generated, services = runs
    assert tested == (*preflight.BAZEL_TEST, f"{target}:design_report_test")
    # The head's collector measures the base and then the head directory.
    assert [c[3:5] for c in collected] == [(preflight.GO_METRICS, "--")] * 2
    assert [Path(str(c[5])) for c in collected] == [tmp_path / "base", Path.cwd()]
    assert services[3:] == ("//tools/lint/servicecheck", "--", tmp_path)
    assert f"--run_under=cd {tmp_path} &&" in generated
    paths = generated[generated.index("--") + 1 :]
    assert [Path(str(path)).is_absolute() for path in paths[:2]] == [True, True]
    assert all(str(path).endswith("factory/cli") for path in paths[:2])
    assert paths[2:] == ("--go", tmp_path / "go-base.json", tmp_path / "go-head.json")
    assert (tmp_path / "go-head.json").read_text(encoding="utf-8") == "report\n"
    assert events.index(tested) < events.index(generated)
    assert not any("-m" in command or "PYTHONPATH" in command for command in events)
    assert not any(envs)
    output = tmp_path / "design-report.md"
    assert output.read_text(encoding="utf-8") == "report\nreport\n"
    assert not any("bash" in command for command in events)


def test_design_report_passes_the_draft_as_the_pull_request_body(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    commands: list[tuple[object, ...]] = []

    async def fake_run(*command: object, **kwargs: object) -> bytes:
        commands.append(command)
        return b"report\n" if kwargs.get("capture") else b""

    mocker.patch.object(preflight, "run", autospec=True, side_effect=fake_run)
    work, scratch = tmp_path / "work", tmp_path / "scratch"
    (work / ".github").mkdir(parents=True)
    scratch.mkdir()
    monkeypatch.chdir(work)

    def generated() -> tuple[object, ...]:
        commands.clear()
        asyncio.run(preflight.design_report(tmp_path / "base", scratch))
        return next(c for c in commands if "--go" in c)

    assert "--pr-body" not in generated()
    draft = work / ".github" / "PULL_REQUEST_DRAFT.md"
    draft.write_text("Dependency: `d` — why\n", encoding="utf-8")
    command = generated()
    position = command.index("--pr-body")
    assert command[position + 1] == draft.resolve()
    assert position < command.index("--go")


def test_pr_size_after_a_stack_conflict_measures_from_the_default_branch_merge_base(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    commands = _record_commands(mocker)
    merge_bases = {
        "base-sha": "stack-merge-base",
        preflight.DEFAULT_BASE: "default-merge-base",
    }

    async def fake_git(*args: str) -> str:
        if args[0] == "merge-tree":
            raise preflight.CheckError(returncode=1)
        if args[0] == "merge-base":
            return merge_bases[args[1]]
        return {"branch": "agent/x"}.get(args[0], "")

    mocker.patch.object(preflight, "git", autospec=True, side_effect=fake_git)
    stacked = preflight.Revisions("base-sha", "merge-sha", "head-sha", "origin/stack")

    asyncio.run(preflight.check("pr-size", stacked, tmp_path))

    measured = next(command for command in commands if PR_SIZE_TARGET in command)
    assert measured[-2:] == ("default-merge-base", "head-sha")


def test_agent_stage_set_includes_range_checks() -> None:
    assert "pr-size" in preflight.AGENT_CHECKS
    assert "commit-subjects" in preflight.AGENT_CHECKS
    assert "design-report" in preflight.AGENT_CHECKS
    assert len(preflight.AGENT_CHECKS) == 6


@pytest.mark.parametrize(
    ("paths", "tidy"),
    [
        (["MODULE.bazel"], True),
        (["MODULE.bazel.lock"], True),
        (["factory/agent-capacity/go.mod"], True),
        (["go.mod"], True),
        (["rules/MODULE.bazel"], False),
        (["factory/ops/main.go", "docs/go.mod.md", "lib/MODULE.bazel.bak"], False),
        ([], False),
    ],
)
def test_agent_stage_set_adds_module_tidy_when_a_module_file_changed(
    paths: list[str], *, tidy: bool
) -> None:
    expected = (
        (*preflight.AGENT_CHECKS, "module-tidy") if tidy else (preflight.AGENT_CHECKS)
    )

    assert preflight.agent_checks_for(paths) == expected


@pytest.mark.parametrize(
    ("paths", "coverage"),
    [
        (["factory/cli/src/afakt/command.py"], True),
        (["README.md", "factory/cli/tests/unit/test_command.py"], True),
        (["ops/templates/a.j2", "rules/lint/preflight/preflight.py"], False),
        (["factory/cli-tools/main.py"], False),
        ([], False),
    ],
)
def test_agent_stage_set_adds_cli_coverage_for_a_factory_cli_change(
    paths: list[str], *, coverage: bool
) -> None:
    expected = (
        (*preflight.AGENT_CHECKS, "cli-coverage")
        if coverage
        else preflight.AGENT_CHECKS
    )

    assert preflight.agent_checks_for(paths) == expected


def test_agent_record_waits_for_cli_coverage_when_factory_cli_changed(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, replies = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    replies["diff", "--name-only", "-z", "--no-renames", BASE, HEAD] = (
        "factory/cli/src/afakt/command.py\0"
    )
    _record_ran(mocker)
    monkeypatch.setenv(RUN_ENV, "1")
    agent_record = records / f"{HEAD}.agent"

    for stage in preflight.AGENT_CHECKS:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0
    assert not agent_record.exists()

    _argv(mocker, "--check", "cli-coverage")
    assert asyncio.run(preflight.main()) == 0
    assert agent_record.exists()


def test_agent_record_waits_for_module_tidy_when_a_module_file_changed(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, replies = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    replies["diff", "--name-only", "-z", "--no-renames", BASE, HEAD] = (
        "factory/agent-capacity/go.mod\0"
    )
    _record_ran(mocker)
    monkeypatch.setenv(RUN_ENV, "1")
    agent_record = records / f"{HEAD}.agent"

    for stage in preflight.AGENT_CHECKS:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0
    assert not agent_record.exists()

    _argv(mocker, "--check", "module-tidy")
    assert asyncio.run(preflight.main()) == 0
    assert agent_record.exists()


def test_agent_commands_record_aggregate_only_after_all_pass(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    _record_ran(mocker)
    monkeypatch.setenv(RUN_ENV, "1")
    agent_record = records / f"{HEAD}.agent"

    for stage in preflight.AGENT_CHECKS[:-1]:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0
        assert not agent_record.exists()
        assert not (records / HEAD).exists()

    _argv(mocker, "--check", "commit-subjects")
    assert asyncio.run(preflight.main()) == 0
    assert agent_record.read_text(encoding="utf-8") == (
        f"tree {TREE}\nbase {BASE}\nresult pass\n"
    )
    assert not (records / HEAD).exists()


def test_agent_failing_rerun_invalidates_prior_pass_and_preserves_full_fail(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, _ = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    failing: set[str] = set()
    _record_ran(mocker, failing)
    monkeypatch.setenv(RUN_ENV, "1")
    full_fail = f"tree {TREE}\nbase {BASE}\nresult fail actionlint\n"
    records.mkdir(parents=True)
    (records / HEAD).write_text(full_fail, encoding="utf-8")

    for stage in preflight.AGENT_CHECKS:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0
    agent_record = records / f"{HEAD}.agent"
    assert agent_record.exists()
    assert (records / HEAD).read_text(encoding="utf-8") == full_fail

    failing.add("prose")
    _argv(mocker, "--check", "prose")
    assert asyncio.run(preflight.main()) == 1
    assert not agent_record.exists()
    assert "prose PASS" not in (records / f"{HEAD}.stages").read_text(encoding="utf-8")
    assert (records / HEAD).read_text(encoding="utf-8") == full_fail


def test_agent_records_are_isolated_between_heads(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    records, replies = _setup_fake_repo(tmp_path, monkeypatch, mocker)
    _record_ran(mocker)
    monkeypatch.setenv(RUN_ENV, "1")
    for stage in preflight.AGENT_CHECKS:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0

    head2, tree2 = "d" * 40, "e" * 40
    replies["rev-parse", "HEAD"] = head2
    replies["merge-base", BASE, head2] = BASE
    replies["diff", "--name-only", "-z", "--no-renames", BASE, head2] = "tracked\0"
    replies["rev-parse", f"{head2}^{{tree}}"] = tree2

    _argv(mocker, "--check", "gazelle")
    assert asyncio.run(preflight.main()) == 0
    assert not (records / f"{head2}.agent").exists()
    assert (records / f"{HEAD}.agent").exists()

    for stage in set(preflight.AGENT_CHECKS) - {"gazelle"}:
        _argv(mocker, "--check", stage)
        assert asyncio.run(preflight.main()) == 0
    assert (records / f"{head2}.agent").read_text(encoding="utf-8") == (
        f"tree {tree2}\nbase {BASE}\nresult pass\n"
    )


def _drive_stage(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    mocker: MockerFixture,
    outcomes: list[bool],
) -> tuple[preflight.Outcome, list[str]]:
    """Run the prose stage; each False outcome is a timeout."""
    calls: list[str] = []

    async def fake_check(name: str, *_args: object, **_kwargs: object) -> None:
        calls.append(name)
        if not outcomes.pop(0):
            message = "bazelisk timed out after 580 seconds"
            raise TimeoutError(message)

    log = tmp_path / "run.log"
    monkeypatch.setenv("AFAKT_RUN_LOG", str(log))
    mocker.patch.object(preflight, "check", autospec=True, side_effect=fake_check)
    revisions = preflight.Revisions("base", "merge", "head", "origin/main")
    outcome = asyncio.run(preflight.stage("prose", revisions, tmp_path, []))
    return outcome, calls


def test_stage_that_times_out_once_is_retried_and_passes(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    outcome, calls = _drive_stage(tmp_path, monkeypatch, mocker, [False, True])

    assert outcome is True
    assert calls == ["prose", "prose"]


def test_stage_that_times_out_twice_records_stage_and_limit(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    outcome, calls = _drive_stage(tmp_path, monkeypatch, mocker, [False, False])

    assert outcome is False
    assert calls == ["prose", "prose"]
    log = (tmp_path / "run.log").read_text()
    assert "prose timed out twice: bazelisk timed out after 580 seconds" in log


def test_agent_stage_stops_at_its_stage_limit(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mocker: MockerFixture
) -> None:
    async def slow_check(*_args: object, **_kwargs: object) -> None:
        await asyncio.Future()

    log = tmp_path / "run.log"
    monkeypatch.setenv("AFAKT_RUN_LOG", str(log))
    monkeypatch.setenv(RUN_ENV, "example")
    mocker.patch.object(preflight, "AGENT_STAGE_SECONDS", {"prose": 0})
    check = mocker.patch.object(
        preflight, "check", autospec=True, side_effect=slow_check
    )
    revisions = preflight.Revisions("base", "merge", "head", "origin/main")

    async def run_stage() -> preflight.Outcome:
        return await asyncio.wait_for(
            preflight.stage("prose", revisions, tmp_path, []), timeout=1
        )

    assert asyncio.run(run_stage()) is False
    check.assert_awaited_once()
    assert "preflight: prose timed out" in log.read_text()


def test_rules_workspace_runs_both_pyrefly_checks(workspace: Path) -> None:
    tools = workspace / "rules/tools"
    tools.mkdir(parents=True)
    (tools / "BUILD.bazel").touch()
    assert preflight.fixed_command("pyrefly-cli") == (
        *preflight.BAZEL_TEST,
        "@afakt_rules//tools:pyrefly_test",
        "@afakt_rules_python//private:pyrefly_test",
    )
