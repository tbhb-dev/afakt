# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard CI's bases, the scan of new commits, the signed image and the split lint."""

import json
import os
import re
import shutil
import subprocess
from pathlib import Path
from typing import Any

import pytest
import yaml

PR_BASE = "github.event_name == 'pull_request' && format('{0}^1', github.sha)"
QUEUE_BASE = "github.event.merge_group.base_sha"
PUSH_BASE = "github.event.before"

# All that a job holding a signing token may use and run. A new action or command
# in such a job fails until someone adds it here, having seen that it builds nothing.
SIGNING_ACTIONS = {
    "actions/checkout",
    "actions/download-artifact",
    "actions/upload-artifact",
    "oras-project/setup-oras",
    "sigstore/cosign-installer",
}
# Whole lines, so that nothing hides behind a pipe, a substitution or a wrapper.
SIGNING_LINES = {
    'repo="ghcr.io/tbhb-dev/afakt-$IMAGE"',
    "version=$(ci/release/version.sh | sed -n 's/^image=//p')",
    'echo "$GH_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin',
    'ci/release/push-built.sh "$RUNNER_TEMP/layout" "$DIGEST" "$repo:$version"',
    "if [[ -z $DIGEST ]]; then exit 0; fi",
    'ci/release/sign-image.sh "$repo" "$DIGEST" "$version"',
    "if [[ -f $RUNNER_TEMP/vm-base/version ]]; then",
    'read -r version < "$RUNNER_TEMP/vm-base/version"',
    'echo "version=$version" >> "$GITHUB_OUTPUT"',
    "fi",
    "target=${IMAGE#vm-base-}",
    "digest=$(",
    'cd "$RUNNER_TEMP/vm-base/signed"',
    (
        "oras push --format 'go-template={{.digest}}' "
        '"ghcr.io/tbhb-dev/afakt-$IMAGE:$VERSION" \\'
    ),
    '"$target.tar:application/vnd.afakt.vm.v1.tar"',
    ")",
    ('ci/release/sign-image.sh "ghcr.io/tbhb-dev/afakt-$IMAGE" "$digest" "$VERSION"'),
}
SIGNING_SCRIPTS = {
    "bundle.py",
    "latest-build.sh",  # sign-image.sh runs it.
    "push-built.sh",
    "push-tag.sh",
    "sign-image.sh",
    "version.sh",
}
BUILD_COMMAND = re.compile(
    r"\b(?:bazel|bazelisk|make|cmake|ninja|gcc|clang|cargo|npm|pnpm|yarn|xcodebuild"
    r"|buildah|go (?:build|run|install|test)|docker (?:build|buildx|run))\b"
)
# Jobs that build while they can sign, from before tbhb-dev/afakt#534. Splitting
# them is tbhb-dev/afakt#545. Don't add to this: split the job.
KNOWN_BUILDERS = {
    # Signs the binaries that it builds, in the test that verifies them.
    "ci.yml:binary": {
        "./.github/actions/remote-cache",
        "bazel",
        "bazel-contrib/setup-bazel",
        # Both helpers run bazel build --nobuild to fetch before builds.
        "fetch-retry.ps1",
        "fetch-retry.sh",
        "hang-watchdog.ps1",
        "keep-crash.sh",  # Builds nothing. It only saves logs of the runner.
    },
    "release.yml:publish": {"go install"},
    # Compiles a pinned OpenSSL to check the module signatures.
    "base-images.yml:vm-base-publish": {
        'openssl=$(ci/release/openssl4.sh "$RUNNER_TEMP/openssl")',
        (
            "PATH=$openssl:$PATH ci/release/prepare-vm-base.sh publish "
            '"$RUNNER_TEMP/vm-base" \\'
        ),
        '"$RUNNER_TEMP/signed/modules-${IMAGE#vm-base-}"',
    },
}
# The whole job that tests the image with the agents, without the actions' pins.
AGENT_JOB: dict[str, Any] = {
    "name": "Test the agents' image (${{ matrix.runner }})",
    "needs": "choose",
    "if": (
        "${{ !cancelled() && (github.event_name == 'push' || "
        "needs.choose.outputs.agents != 'false') }}"
    ),
    "strategy": {
        "fail-fast": False,
        "matrix": {
            "include": [
                {
                    "runner": "ubuntu-26.04",
                    "test": "//images/workload-agents:version_amd64_test",
                },
                {
                    "runner": "ubuntu-26.04-arm",
                    "test": "//images/workload-agents:version_arm64_v8_test",
                },
            ]
        },
    },
    "runs-on": "${{ matrix.runner }}",
    "timeout-minutes": 30,
    "permissions": {"contents": "read"},
    "steps": [
        {
            "name": "Check out the repository",
            "uses": "actions/checkout",
            "with": {"persist-credentials": False},
        },
        {
            "name": "Set up Bazel",
            "uses": "bazel-contrib/setup-bazel",
            "with": {"cache-save": False},
        },
        {
            "name": "Test the image",
            "env": {"TEST": "${{ matrix.test }}"},
            "run": (
                'bazel test --config=ci "$GO_ACTION_ENV" --test_output=all '
                '--stamp --embed_label="v0.0.0-test+$GITHUB_SHA" '
                "${{ matrix.runner == 'ubuntu-26.04-arm' && "
                "'//images/base-alpine:af_arm64_v8_test "
                "//images/base-alpine:user_arm64_v8_test "
                "//images/base-ubuntu:af_arm64_v8_test' || '' }} \"$TEST\""
            ),
        },
    ],
}
# These two build in too many lines to list, so only known build tools are named.
BUILD_TOOLS_ONLY = {"ci.yml:binary", "release.yml:publish"}


LINT_JOBS = [f"lint-{part}" for part in range(4)]


def ci() -> dict[str, Any]:
    return yaml.safe_load(Path(".github/workflows/ci.yml").read_text())


def step(job: str, name: str) -> dict[str, Any]:
    return next(s for s in ci()["jobs"][job]["steps"] if s.get("name") == name)


def bash(script: str, env: dict[str, str], cwd: Path | None = None) -> tuple[int, str]:
    """Run a step's script as a runner does, and return its status and errors."""
    done = subprocess.run(
        ["bash", "-e", "-c", script],
        env={"PATH": os.environ["PATH"]} | env,
        cwd=cwd,
        check=False,
        capture_output=True,
        text=True,
        timeout=30,
    )
    return done.returncode, done.stderr


def test_four_jobs_share_the_lint() -> None:
    jobs = ci()["jobs"]
    assert [name for name in jobs if name.startswith("lint-")] == LINT_JOBS
    job = jobs["lint-0"]
    assert all(jobs[name] == job for name in LINT_JOBS)
    assert "name" not in job  # Each check then has its job's ID.
    assert job["needs"] == "choose"
    assert job["if"] == "needs.choose.outputs.split_lint == 'true'"
    assert job["permissions"] == {"contents": "read"}
    assert job["environment"] == (
        "${{ github.event_name == 'merge_group' && 'cache' || '' }}"
    )
    assert job["outputs"] == {"ran": "${{ steps.lint.outcome }}"}
    lint = job["steps"][-1]
    assert lint["id"] == "lint"
    assert '--repo_env=AFAKT_GOLANGCI_PART="${GITHUB_JOB#lint-}"' in lint["run"]
    assert lint["run"].endswith(" //:golangci_lint_test")
    assert "continue-on-error" not in lint
    assert set(LINT_JOBS) <= set(jobs["conclusion"]["needs"])
    assert {"choose", "lint"} <= set(jobs["conclusion"]["needs"])
    split = "${{ steps.choose.outputs.split_lint }}"
    assert jobs["choose"]["outputs"]["split_lint"] == split
    delegated = "${{ steps.lint.outputs.split_lint }}"
    assert jobs["lint"]["outputs"] == {"delegated": delegated}


def conclude(event: str, change: dict[str, Any]) -> int:
    """Run the final check of a run whose other jobs passed or stayed out."""
    jobs = ci()["jobs"]
    off = [] if event == "push" else ["vet"]
    results = {
        name: {"result": "skipped" if name in off else "success"}
        for name in jobs["conclusion"]["needs"]
    }
    first = "github.event_name != 'push' && 'vet' || ''"
    assert first in step("conclusion", "Require successful checks")["with"]["skippable"]
    path = Path(".github/actions/ci-conclusion/action.yml")
    run = yaml.safe_load(path.read_text())["runs"]["steps"][-1]["run"]
    env = {"NEEDS": json.dumps(results | change), "SKIPPABLE": " ".join(off)}
    return bash(run, env)[0]


@pytest.mark.parametrize("event", ["pull_request", "merge_group", "push"])
def test_the_other_jobs_all_count(event: str) -> None:
    jobs = ci()["jobs"]
    assert set(jobs) - set(jobs["conclusion"]["needs"]) == {
        "cancel-dropped",
        "conclusion",
    }
    assert conclude(event, {}) == 0
    assert conclude(event, {"checks": {"result": "skipped"}}) == 1


@pytest.mark.parametrize("event", ["pull_request", "merge_group", "push"])
@pytest.mark.parametrize("name", ["lint", "docs"])
@pytest.mark.parametrize("result", ["failure", "cancelled", "skipped", "abandoned"])
def test_a_job_beside_the_tests_must_pass(event: str, name: str, result: str) -> None:
    assert "if" not in ci()["jobs"][name]
    assert conclude(event, {name: {"result": result}}) == 1


def needs(split: str = "true") -> dict[str, Any]:
    """Shape `toJSON(needs)` for a run whose four parts passed."""
    passed = {"result": "success", "outputs": {"ran": "success"}}
    choose = {"result": "success", "outputs": {"split_lint": split}}
    return {"choose": choose} | dict.fromkeys(LINT_JOBS, passed)


def gate(results: dict[str, Any]) -> tuple[int, str]:
    run = step("conclusion", "Require all Go lint parts")["run"]
    return bash(run, {"NEEDS": json.dumps(results)})


def test_four_passed_parts_pass_the_gate() -> None:
    assert gate(needs()) == (0, "")


@pytest.mark.parametrize("name", LINT_JOBS)
@pytest.mark.parametrize(
    "result",
    [
        {"result": "failure", "outputs": {"ran": "failure"}},
        {"result": "cancelled", "outputs": {}},
        {"result": "skipped", "outputs": {}},
        {"result": "abandoned", "outputs": {"ran": "success"}},
        {"result": "success", "outputs": {}},
        None,
    ],
)
def test_an_incomplete_part_fails_the_gate(
    name: str, result: dict[str, Any] | None
) -> None:
    results = needs() | {name: result}
    if result is None:
        del results[name]
    status, errors = gate(results)
    assert status == 1
    assert re.findall(r"^lint-\d", errors, re.MULTILINE) == [name]


@pytest.mark.parametrize("split", ["false", ""])
def test_delegation_without_the_choice_fails_the_gate(split: str) -> None:
    status, errors = gate(needs(split))
    assert status == 1
    assert "The choice to split the lint is" in errors


def test_only_an_explicit_choice_skips_the_parts() -> None:
    assert step("conclusion", "Require all Go lint parts")["if"] == (
        "needs.choose.outputs.split_lint != 'false' || "
        "needs.lint.outputs.delegated == 'true'"
    )
    skippable = step("conclusion", "Require successful checks")["with"]["skippable"]
    names = " ".join(LINT_JOBS)
    assert f"needs.choose.outputs.split_lint == 'false' && '{names}' || ''" in skippable
    path = Path(".github/actions/ci-conclusion/action.yml")
    run = yaml.safe_load(path.read_text())["runs"]["steps"][-1]["run"]
    results = needs("false") | {name: {"result": "skipped"} for name in LINT_JOBS}
    env = {"NEEDS": json.dumps(results)}
    assert bash(run, env | {"SKIPPABLE": names})[0] == 0
    assert bash(run, env | {"SKIPPABLE": ""})[0] == 1


def run_bazel(
    tmp_path: Path,
    where: tuple[str, str],
    selection: list[str] | None,
    change: tuple[str, str] = ("only:a", "go.mod"),
    status: int = 0,
) -> tuple[int, list[str], str]:
    """Run a job's step that builds and tests, with a stand-in for Bazel.

    Without a selection, it's a push to main. The change is the packages to lint
    and the file that changed. Return the step's status, the patterns that Bazel
    got and the step's outputs.
    """
    lint, changed = change
    (tmp_path / "ci/select").mkdir(parents=True)
    shutil.copy("ci/select/choose-jobs.sh", tmp_path / "ci/select")
    (tmp_path / "bazel").write_text(
        f"#!/usr/bin/env bash\n[[ $1 != run ]] || {{ echo {lint}; exit; }}\n"
        "for arg; do [[ $arg != --target_pattern_file=* ]] || "
        f'cp "${{arg#*=}}" got; done\n'
        "[[ -f got ]] || printf '%s\\n' \"$@\" | sed '1,/^--$/d' >got\n"
        "printf '%s\\n' \"$@\" >all\n"
        f"exit {status}\n"
    )
    (tmp_path / "bazel").chmod(0o755)
    targets = "".join(f"{label}\n" for label in selection or [])
    (tmp_path / "targets").write_text(targets)
    git = "git -c user.name=t -c user.email=t@example.org -c commit.gpgsign=false"
    setup = (
        f"git init -q && {git} commit -q --allow-empty -m base && "
        f"echo >{changed} && git add {changed} && {git} commit -qm change"
    )
    assert bash(setup, {}, tmp_path)[0] == 0
    workflow_env = ci()["env"]
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "BASE_SHA": "HEAD^",
        "GITHUB_EVENT_NAME": "push" if selection is None else "pull_request",
        "GITHUB_OUTPUT": str(tmp_path / "output"),
        "GO_ACTION_ENV": "--action_env=GOPROXY=off",
        "OUTPUTS": "--remote_download_outputs=all",
        "LINT_TARGETS": workflow_env["LINT_TARGETS"],
        "DOCS_TARGETS": workflow_env["DOCS_TARGETS"],
        "RUNNER_TEMP": str(tmp_path),
        "TARGETS": str(tmp_path / "targets"),
    }
    run = re.sub(
        r"\$\{\{ env\.(\w+) \}\}",
        lambda name: workflow_env[name[1]],
        step(*where)["run"],
    )
    code = bash(run, env, tmp_path)[0]
    output = tmp_path / "output"
    said = output.read_text() if output.exists() else ""
    return code, (tmp_path / "got").read_text().splitlines(), said


TESTS = ("checks", "Build and test affected targets")
LINT = ("lint", "Lint Go code")
DOCS = ("docs", "Build and test the docs")


@pytest.mark.parametrize(
    "selection", [["//:golangci_lint_test", "//a:a_test"], [], ["//..."]]
)
def test_no_target_falls_between_the_jobs(tmp_path: Path, selection: list[str]) -> None:
    lint = run_bazel(tmp_path / "lint", LINT, selection)
    docs = run_bazel(tmp_path / "docs", DOCS, selection)
    assert "//:golangci_lint_test" in lint[1]
    assert "//docs/..." in docs[1]
    others = [f"-{target}" for target in lint[1] + docs[1]]
    got = run_bazel(tmp_path / "tests", TESTS, selection)
    assert got == (0, [*selection, *others], "")


@pytest.mark.parametrize(
    "name", ["Build with Go module downloads disabled", "Run all tests"]
)
def test_main_splits_every_target_in_the_same_way(tmp_path: Path, name: str) -> None:
    lint = run_bazel(tmp_path / "lint", LINT, None, ("all", ".golangci.yml"))
    docs = run_bazel(tmp_path / "docs", DOCS, None)
    # The four lint jobs stay out on main, so `lint` keeps the lint test.
    assert "//:golangci_lint_test" in lint[1]
    assert "--repo_env=AFAKT_LINT_PACKAGES=all" in (
        (tmp_path / "lint/all").read_text().splitlines()
    )
    others = [f"-{target}" for target in lint[1] + docs[1]]
    got = run_bazel(tmp_path / "tests", ("checks", name), None)
    assert got == (0, ["//...", *others], "")


DISK_JOBS = [("ci.yml", "checks"), ("ci.yml", "lint"), ("ci.yml", "docs")]
DISK_JOBS += [("mac-cache.yml", "build"), ("mac-cache.yml", "windows")]


def test_only_main_saves_a_disk_cache_for_the_jobs_that_restore_it() -> None:
    saves = {}
    for path in Path(".github/workflows").glob("*.y*ml"):
        for name, job in yaml.safe_load(path.read_text())["jobs"].items():
            for used in job.get("steps", []):
                if used.get("uses") == "./.github/actions/save-disk-cache":
                    saves[path.name, name] = used
                    assert used == job["steps"][-1]
                    assert used["with"] == {"passed": "${{ job.status == 'success' }}"}
    assert set(saves) == set(DISK_JOBS)
    for (workflow, _), save in saves.items():
        push = " && github.event_name == 'push'" if workflow == "ci.yml" else ""
        assert save["if"] == f"${{{{ !cancelled(){push} }}}}"
    keys = [
        used["with"]["key"]
        for action in ("remote-cache", "save-disk-cache")
        for used in action_steps(action)
        if used.get("uses", "").startswith("actions/cache/")
    ]
    assert len(keys) == 2
    assert keys[0] == keys[1]


def action_steps(name: str) -> list[dict[str, Any]]:
    path = Path(".github/actions", name, "action.yml")
    return yaml.safe_load(path.read_text())["runs"]["steps"]


@pytest.mark.parametrize(
    ("passed", "used", "saved"),
    [("true", 1, True), ("false", 3, True), ("false", 1, False)],
)
def test_a_run_that_failed_early_saves_no_disk_cache(
    tmp_path: Path, passed: str, used: int, *, saved: bool
) -> None:
    disk = tmp_path / ".cache/bazel-disk"
    disk.mkdir(parents=True)
    start = tmp_path / "bazel-disk-start"
    start.touch()
    for part in range(4):
        file = disk / str(part)
        file.write_bytes(os.urandom(2 << 20))
        time = start.stat().st_mtime + (60 if part < used else -60)
        os.utime(file, (time, time))
    (tmp_path / "bazel").write_text("#!/bin/sh\n")
    (tmp_path / "bazel").chmod(0o755)
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "HOME": str(tmp_path),
        "RUNNER_TEMP": str(tmp_path),
        "GITHUB_OUTPUT": str(tmp_path / "output"),
        "PASSED": passed,
    }
    assert bash(action_steps("save-disk-cache")[0]["run"], env) == (0, "")
    assert len(list(disk.iterdir())) == used
    assert (tmp_path / "output").exists() == saved


def test_the_lint_jobs_take_the_lint_test(tmp_path: Path) -> None:
    code, got, said = run_bazel(tmp_path, LINT, [], ("all", ".golangci.yml"))
    assert (code, said) == (0, "split_lint=true\n")
    assert got[-1] == "-//:golangci_lint_test"


@pytest.mark.parametrize(
    ("lint", "changed", "output"),
    [("only:a", ".golangci.yml", ""), ("all", "go.mod", "split_lint=false\n")],
)
def test_other_changes_keep_the_lint_test(
    tmp_path: Path, lint: str, changed: str, output: str
) -> None:
    code, got, said = run_bazel(tmp_path, LINT, [], (lint, changed))
    assert (code, said) == (0, output)
    assert "-//:golangci_lint_test" not in got


@pytest.mark.parametrize(("status", "code"), [(4, 0), (3, 3)])
def test_only_a_selection_without_tests_passes(
    tmp_path: Path, status: int, code: int
) -> None:
    got = run_bazel(tmp_path, TESTS, [], status=status)
    assert got[0] == code


def can_sign(workflow: dict[str, Any], job: dict[str, Any]) -> bool:
    permissions = job.get("permissions", workflow.get("permissions", {}))
    if isinstance(permissions, str):
        return permissions == "write-all"
    return permissions.get("id-token") == "write"


def builds(job: dict[str, Any], *, by_line: bool = True) -> set[str]:
    """Name each thing in the job that builds, or that nobody has vetted."""
    # A job that calls a reusable workflow has no steps to read.
    found = {job["uses"]} if "uses" in job else set()
    for step in job.get("steps", []):
        action = step.get("uses", "").split("@")[0]
        if action and action not in SIGNING_ACTIONS:
            found.add(action)
        run = re.sub(r"(?m)^\s*#.*$", "", step.get("run", ""))
        if by_line:
            lines = {line.strip() for line in run.splitlines()}
            found.update(lines - SIGNING_LINES - {""})
            # A shell of the step's own choosing is a command too.
            if "shell" in step:
                found.add(step["shell"])
        else:
            found.update(BUILD_COMMAND.findall(run))
            scripts = re.findall(r"[\w.-]+\.(?:sh|py|ps1)\b", run)
            found.update(set(scripts) - SIGNING_SCRIPTS)
    return found


@pytest.mark.parametrize("job", ["checks", "lint", "files", "choose"])
def test_ci_base(job: str) -> None:
    workflow = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())
    bases = f"{PR_BASE} || {QUEUE_BASE} || {PUSH_BASE}"
    assert workflow["env"]["BASE_SHA"] == "${{ " + bases + " }}"
    steps = workflow["jobs"][job]["steps"]
    checkout = next(
        step for step in steps if step["name"] == "Check out the repository"
    )
    assert checkout["with"]["fetch-depth"] == 0
    assert not [step for step in steps if "BASE_SHA" in step.get("env", {})]


def test_the_tests_wait_for_the_caches() -> None:
    steps = ci()["jobs"]["checks"]["steps"]
    # The selection's outputs must never come from a step that may still run.
    [caches] = [step for step in steps if step.get("background")]
    [wait] = [step for step in steps if "wait" in step]
    assert caches["uses"] == "./.github/actions/remote-cache"
    assert wait["wait"] == caches["id"]
    assert "continue-on-error" not in caches | wait
    first = next(step for step in steps if "bazel " in step.get("run", ""))
    order = [caches, step("checks", "Select affected targets"), wait, first]
    assert order == sorted(order, key=steps.index)


def idle_steps(jobs: dict[str, Any]) -> list[tuple[str, dict[str, Any]]]:
    """List the steps with nothing to run, which actionlint.yaml hides in ci.yml."""
    return [
        (name, step)
        for name, job in jobs.items()
        for step in job.get("steps", [])
        if not (step.get("run") or step.get("uses"))
    ]


def test_only_the_wait_has_nothing_to_run() -> None:
    [(name, idle)] = idle_steps(ci()["jobs"])
    assert name == "checks"
    assert "wait" in idle


def test_a_step_with_only_a_name_is_found_in_every_job() -> None:
    names = [name for name, job in ci()["jobs"].items() if "steps" in job]
    assert len(names) > 1
    planted = {"name": "Planted"}
    for name in names:
        jobs = ci()["jobs"]
        jobs[name]["steps"].append(planted)
        assert (name, planted) in idle_steps(jobs)


def test_new_commits_are_scanned() -> None:
    workflow = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())
    steps = [
        step
        for step in workflow["jobs"]["files"]["steps"]
        if "//:gitleaks_history_test" in step.get("run", "")
    ]
    assert len(steps) == 1
    assert "if" not in steps[0]
    assert "continue-on-error" not in steps[0]
    options = steps[0]["run"].split()
    assert '--test_env=GITLEAKS_HISTORY_RANGE="$BASE_SHA..$GITHUB_SHA"' in options
    assert "--test_output=all" in options


def test_affected_targets_base() -> None:
    action = yaml.safe_load(
        Path(".github/actions/affected-targets/action.yml").read_text()
    )
    step = next(step for step in action["runs"]["steps"] if step.get("id") == "select")
    assert (
        step["env"]["BASE_SHA"]
        == "${{ " + f"{PR_BASE} || {QUEUE_BASE} || inputs.base" + " }}"
    )
    assert (
        step["env"]["HEAD_SHA"]
        == "${{ github.event.merge_group.head_sha || github.sha }}"
    )


@pytest.mark.parametrize(
    ("event", "pull_request", "uploads"),
    [("pull_request", "7", False), ("merge_group", "", True), ("push", "", True)],
)
def test_only_main_and_the_merge_queue_upload_to_the_remote_cache(
    tmp_path: Path, event: str, pull_request: str, *, uploads: bool
) -> None:
    action = yaml.safe_load(Path(".github/actions/remote-cache/action.yml").read_text())
    (step,) = (
        s for s in action["runs"]["steps"] if s["name"] == "Use the remote cache"
    )
    for tool in ("curl", "tailscale"):  # The cache answers, over a direct connection.
        (tmp_path / tool).write_text("#!/bin/sh\necho pong from cache\n")
        (tmp_path / tool).chmod(0o755)
    env = {
        "PATH": f"{tmp_path}:{os.environ['PATH']}",
        "HOME": str(tmp_path),
        "RUNNER_TEMP": str(tmp_path),
        "GITHUB_REPOSITORY": "example/repo",
        "CACHE_URL": "http://cache.example:1",
        "JOINED": "success",
        "TOKEN": "made-up",
        "PULL_REQUEST_HEADER": pull_request,
        "EVENT": event,
        "REF": "refs/heads/main",
    }
    subprocess.run(["bash", "-eo", "pipefail", "-c", step["run"]], env=env, check=True)
    options = (tmp_path / ".bazelrc").read_text()
    assert "common --remote_cache=http://cache.example:1\n" in options
    assert ("--remote_upload_local_results" in options) == uploads
    assert ("Bazel-Cache-Pull-Request=example/repo/7\n" in options) != uploads


def test_preview_base() -> None:
    steps = yaml.safe_load(Path(".github/workflows/previews-build.yml").read_text())[
        "jobs"
    ]["build"]["steps"]
    checkout = next(
        step for step in steps if step["name"] == "Check out the repository"
    )
    assert checkout["with"]["fetch-depth"] == 0
    step = next(step for step in steps if step.get("id") == "affected")
    # A push has no trial merge, so the base is where the branch left main.
    assert "BASE_SHA=$(git merge-base origin/main HEAD)\n" in step["run"]
    assert "BASE_SHA" not in step["env"]


def test_vz_inputs_are_signed_for_their_kernel() -> None:
    steps = yaml.safe_load(Path(".github/workflows/vz.yml").read_text())["jobs"][
        "inputs"
    ]["steps"]
    run = next(step for step in steps if step["name"].startswith("Build vm-base"))[
        "run"
    ]
    # The guest kernel panics on an unsigned module, which only a Mac would show.
    key, build, sign = (
        run.index(command)
        for command in (
            "sign-test-vm-base.sh key",
            "with-btf-tools.sh arm64 build //images/vm-base:arm64 ",
            "sign-test-vm-base.sh sign",
        )
    )
    assert key < build < sign


def test_only_main_image_publishers_can_sign() -> None:
    workflow = yaml.safe_load(Path(".github/workflows/base-images.yml").read_text())
    # YAML 1.1 reads the `on` key as true.
    assert workflow[True] == {"push": {"branches": ["main"]}}
    assert workflow["permissions"] == {}
    signers = {
        name: job for name, job in workflow["jobs"].items() if can_sign(workflow, job)
    }
    assert set(signers) == {"publish", "vm-base-publish"}
    for job in signers.values():
        assert "github.ref == 'refs/heads/main'" in job["if"]
        assert job["environment"] == "image-signing"
        runs = "".join(step.get("run", "") for step in job["steps"])
        # Only sign-image.sh moves latest, after it verifies.
        assert "ci/release/sign-image.sh" in runs
        assert "latest" not in runs


def test_pruning_images_only_lists_them() -> None:
    workflow = yaml.safe_load(Path(".github/workflows/prune-images.yml").read_text())
    assert workflow[True] == {"schedule": [{"cron": "27 * * * *"}]}
    assert workflow["permissions"] == {}
    (job,) = workflow["jobs"].values()
    assert job["if"] == "github.repository == 'tbhb-dev/afakt'"
    assert job["concurrency"] == "prune-images"
    # A deleted signature can't be made again, so deleting waits for the operator's yes.
    assert job["permissions"] == {"contents": "read", "packages": "read"}
    run = job["steps"][-1]["run"]
    assert run.endswith("\npython3 ci/release/prune_bases.py --dry-run\n")
    assert run.count("prune_bases.py") == 1


def check_agent_image(name: str, text: str) -> None:
    """Allow ci.yml's job that tests the image with the agents, and no more.

    A package that a workflow of this public repository creates is public, and
    the agents' licenses don't let us publish their programs.
    """
    if name == "ci.yml":
        workflow = yaml.safe_load(text)
        assert workflow["permissions"] == {"contents": "read"}
        assert set(workflow["env"]) == {
            "BASE_SHA",
            "DOCS_TARGETS",
            "GO_ACTION_ENV",
            "LINT_TARGETS",
            "OTHER_TARGETS",
            "OUTPUTS",
        }
        assert workflow["env"]["GO_ACTION_ENV"] == "--action_env=GOPROXY=off"
        assert "defaults" not in workflow
        job = workflow["jobs"]["agent-image"]
        for step in job["steps"]:
            if "uses" in step:
                step["uses"], pin = step["uses"].split("@")
                assert re.fullmatch("[0-9a-f]{40}", pin)
        assert job == AGENT_JOB
        for entry in AGENT_JOB["strategy"]["matrix"]["include"]:
            line = f"test: {entry['test']}\n"
            assert text.count(line) == 1
            text = text.replace(line, "")
    assert "workload-agents" not in text, name


def test_workflows_only_test_the_image_with_agents() -> None:
    for path in Path(".github/workflows").glob("*.y*ml"):
        check_agent_image(path.name, path.read_text())


@pytest.mark.parametrize(
    ("old", "new"),
    [
        # More rights, secrets or an environment for the job.
        ("      contents: read\n", "      contents: read\n      packages: write\n"),
        ("      contents: read\n", "      contents: read\n      id-token: write\n"),
        ("    timeout-minutes: 30\n", "    environment: cache\n"),
        ("TEST: ${{ matrix.test }}", "TEST: ${{ secrets.TOKEN }}"),
        # A way out for the programs.
        ('"$TEST"\n', '"$TEST"\n      - uses: actions/upload-artifact@' + "0" * 40),
        ('"$TEST"\n', '"$TEST"\n      - uses: actions/cache@' + "0" * 40),
        ('"$TEST"\n', '"$TEST"\n      - run: docker push example.org/x\n'),
        ('"$TEST"\n', '"$TEST" --remote_cache=https://example.org\n'),
        ("cache-save: false", "disk-cache: true"),
        # Any other name of the image.
        ("version_amd64_test\n", "version_amd64_test_push\n"),
        ("version_amd64_test\n", "index\n"),
        ("jobs:\n", "# ghcr.io/tbhb-dev/afakt-workload-agents\njobs:\n"),
        ("jobs:\n", "# //images/workload-agents:version_amd64_test\njobs:\n"),
    ],
)
def test_more_than_the_two_tests_is_caught(old: str, new: str) -> None:
    text = Path(".github/workflows/ci.yml").read_text()
    head, mark, job = text.partition("\n  agent-image:\n")
    if old == "jobs:\n":
        head = head.replace(old, new)
    else:
        assert old in job
        job = job.replace(old, new, 1)
    with pytest.raises((AssertionError, yaml.YAMLError)):
        check_agent_image("ci.yml", head + mark + job)


def test_another_workflow_cannot_name_the_image_with_agents() -> None:
    with pytest.raises(AssertionError):
        check_agent_image(
            "base-images.yml",
            "run: bazel test //images/workload-agents:version_amd64_test\n",
        )


def test_no_job_that_can_sign_runs_a_build() -> None:
    found = {}
    for path in Path(".github/workflows").glob("*.y*ml"):
        workflow = yaml.safe_load(path.read_text())
        for name, job in workflow["jobs"].items():
            key = f"{path.name}:{name}"
            by_line = key not in BUILD_TOOLS_ONLY
            if can_sign(workflow, job) and (names := builds(job, by_line=by_line)):
                found[key] = names
    assert found == KNOWN_BUILDERS
    for script in SIGNING_SCRIPTS:
        text = Path("ci/release", script).read_text()
        assert not BUILD_COMMAND.findall(re.sub(r"(?m)^\s*#.*$", "", text)), script


@pytest.mark.parametrize(
    "job",
    [
        {"steps": [{"run": "bazel build //images/base-alpine:index"}]},
        {"steps": [{"run": "make install"}]},
        {"steps": [{"run": "ci/release/build.sh v1"}]},
        {"steps": [{"uses": "docker/build-push-action@abc"}]},
        {"uses": "./.github/workflows/build.yml"},
        {"steps": [{"run": "pip install build"}]},
        {"steps": [{"run": "just build"}]},
        {"steps": [{"run": "ci/release/build"}]},
        {"steps": [{"run": 'echo "version=$version" >> "$GITHUB_OUTPUT"; just'}]},
        {"steps": [{"run": "fi", "shell": "just {0}"}]},
    ],
)
def test_a_build_added_to_a_signing_job_is_caught(job: dict[str, Any]) -> None:
    for permissions in ({"id-token": "write"}, "write-all"):
        assert can_sign({}, {**job, "permissions": permissions})
        assert can_sign({"permissions": permissions}, job)
    assert builds(job)
