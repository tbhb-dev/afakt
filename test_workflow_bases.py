# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard CI's bases, the scan of new commits, the signed image and the split lint."""

import json
import os
import re
import shutil
import subprocess
import sys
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
    "version=$(.github/release/version.sh | sed -n 's/^image=//p')",
    'echo "$GH_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin',
    '.github/release/push-built.sh "$RUNNER_TEMP/layout" "$DIGEST" "$repo:$version"',
    "if [[ -z $DIGEST ]]; then exit 0; fi",
    '.github/release/sign-image.sh "$repo" "$DIGEST" "$version"',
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
    (
        '.github/release/sign-image.sh "ghcr.io/tbhb-dev/afakt-$IMAGE" '
        '"$digest" "$VERSION"'
    ),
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
        "hang-watchdog.ps1",
        "keep-crash.sh",  # Builds nothing. It only saves logs of the runner.
    },
    "release.yml:publish": {"go install"},
    # Compiles a pinned OpenSSL to check the module signatures.
    "base-images.yml:vm-base-publish": {
        'openssl=$(.github/release/openssl4.sh "$RUNNER_TEMP/openssl")',
        (
            "PATH=$openssl:$PATH .github/release/prepare-vm-base.sh publish "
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
    assert [name for name in jobs if name.startswith("lint")] == LINT_JOBS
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
    assert {"choose", "checks"} <= set(jobs["conclusion"]["needs"])
    split = "${{ steps.choose.outputs.split_lint }}"
    assert jobs["choose"]["outputs"]["split_lint"] == split
    delegated = "${{ steps.test.outputs.split_lint }}"
    assert jobs["checks"]["outputs"] == {"delegated": delegated}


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
        "needs.checks.outputs.delegated == 'true'"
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


def build_and_test(
    tmp_path: Path, selection: list[str], lint: str, changed: str, status: int = 0
) -> tuple[int, list[str], str]:
    """Run the step that tests the affected targets, with a stand-in for Bazel.

    Return its status, the patterns that Bazel got and the step's outputs.
    """
    (tmp_path / ".github").mkdir()
    shutil.copy(".github/choose-jobs.sh", tmp_path / ".github")
    (tmp_path / ".github/lint-packages.sh").write_text(f"echo {lint}\n")
    (tmp_path / "bazel").write_text(
        "#!/usr/bin/env bash\nfor arg; do [[ $arg != --target_pattern_file=* ]] || "
        f'cp "${{arg#*=}}" got; done\nexit {status}\n'
    )
    (tmp_path / "bazel").chmod(0o755)
    (tmp_path / "targets").write_text("".join(f"{label}\n" for label in selection))
    git = "git -c user.name=t -c user.email=t@example.org -c commit.gpgsign=false"
    setup = (
        f"git init -q && {git} commit -q --allow-empty -m base && "
        f"echo >{changed} && git add {changed} && {git} commit -qm change"
    )
    assert bash(setup, {}, tmp_path)[0] == 0
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "BASE_SHA": "HEAD^",
        "GITHUB_EVENT_NAME": "pull_request",
        "GITHUB_OUTPUT": str(tmp_path / "output"),
        "GO_ACTION_ENV": "--action_env=GOPROXY=off",
        "RUNNER_TEMP": str(tmp_path),
        "TARGETS": str(tmp_path / "targets"),
    }
    run = step("checks", "Build and test affected targets")["run"]
    code = bash(run, env, tmp_path)[0]
    output = tmp_path / "output"
    said = output.read_text() if output.exists() else ""
    return code, (tmp_path / "got").read_text().splitlines(), said


@pytest.mark.parametrize(
    "selection",
    [["//:golangci_lint_test", "//a:a_test"], ["//:golangci_lint_test"], [], ["//..."]],
)
def test_the_lint_jobs_take_the_lint_test(tmp_path: Path, selection: list[str]) -> None:
    got = build_and_test(tmp_path, selection, "all", ".golangci.yml")
    left = [*selection, "-//:golangci_lint_test"]
    assert got == (0, left, "split_lint=true\n")


@pytest.mark.parametrize(
    ("lint", "changed", "output"),
    [("only:a", ".golangci.yml", ""), ("all", "go.mod", "split_lint=false\n")],
)
def test_other_changes_keep_the_lint_test(
    tmp_path: Path, lint: str, changed: str, output: str
) -> None:
    selection = ["//:golangci_lint_test", "//a:a_test"]
    got = build_and_test(tmp_path, selection, lint, changed)
    assert got == (0, selection, output)


@pytest.mark.parametrize(("status", "code"), [(4, 0), (3, 3)])
def test_only_a_selection_without_tests_passes(
    tmp_path: Path, status: int, code: int
) -> None:
    got = build_and_test(tmp_path, [], "all", ".golangci.yml", status)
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


@pytest.mark.parametrize("job", ["checks", "files", "choose"])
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
        assert ".github/release/sign-image.sh" in runs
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
    assert run.endswith("\npython3 .github/release/prune_bases.py --dry-run\n")
    assert run.count("prune_bases.py") == 1


def check_agent_image(name: str, text: str) -> None:
    """Allow ci.yml's job that tests the image with the agents, and no more.

    A package that a workflow of this public repository creates is public, and
    the agents' licenses don't let us publish their programs.
    """
    if name == "ci.yml":
        workflow = yaml.safe_load(text)
        assert workflow["permissions"] == {"contents": "read"}
        assert set(workflow["env"]) == {"GO_ACTION_ENV", "BASE_SHA"}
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
        text = Path(".github/release", script).read_text()
        assert not BUILD_COMMAND.findall(re.sub(r"(?m)^\s*#.*$", "", text)), script


@pytest.mark.parametrize(
    "job",
    [
        {"steps": [{"run": "bazel build //images/base-alpine:index"}]},
        {"steps": [{"run": "make install"}]},
        {"steps": [{"run": ".github/release/build.sh v1"}]},
        {"steps": [{"uses": "docker/build-push-action@abc"}]},
        {"uses": "./.github/workflows/build.yml"},
        {"steps": [{"run": "pip install build"}]},
        {"steps": [{"run": "just build"}]},
        {"steps": [{"run": ".github/release/build"}]},
        {"steps": [{"run": 'echo "version=$version" >> "$GITHUB_OUTPUT"; just'}]},
        {"steps": [{"run": "fi", "shell": "just {0}"}]},
    ],
)
def test_a_build_added_to_a_signing_job_is_caught(job: dict[str, Any]) -> None:
    for permissions in ({"id-token": "write"}, "write-all"):
        assert can_sign({}, {**job, "permissions": permissions})
        assert can_sign({"permissions": permissions}, job)
    assert builds(job)


LINT_CHECK = "Check switched-off linters and lone settings"


@pytest.mark.parametrize(("first", "judge"), [("base", "base"), (None, "head")])
def test_the_merge_base_judges_the_lint(
    tmp_path: Path, first: str | None, judge: str
) -> None:
    env = {"GIT_CONFIG_GLOBAL": os.devnull, "PATH": os.environ["PATH"]}
    who = ["-c", "user.name=CI", "-c", "user.email=ci"]
    git = ["git", "-C", str(tmp_path), *who]
    subprocess.run([*git, "init", "-q"], check=True, env=env)
    shas = []
    for verdict in (first, "head"):
        if verdict:
            (tmp_path / "rules/lint").mkdir(parents=True, exist_ok=True)
            (tmp_path / "rules/lint/check_lint_baselines.py").write_text(
                f"def main():\n    raise SystemExit('{verdict} judged')\n"
            )
            (tmp_path / "rules/check_lint_baselines.py").write_text(
                "from lint.check_lint_baselines import main\n\nmain()\n"
            )
        subprocess.run([*git, "add", "-A"], check=True, env=env)
        commit = [*git, "commit", "-qm", "x", "--allow-empty", "--no-gpg-sign"]
        subprocess.run(commit, check=True, env=env)
        head = subprocess.check_output([*git, "rev-parse", "HEAD"], env=env)
        shas.append(head.decode().strip())
    # Stands in for `bazel run TARGET -- ARGS`, which runs the hermetic Python.
    skip = 'while [ "$1" != -- ]; do shift; done\nshift\n'
    (tmp_path / "bazel").write_text(f'#!/bin/sh\n{skip}exec {sys.executable} "$@"\n')
    (tmp_path / "bazel").chmod(0o755)
    env["PATH"] = f"{tmp_path}{os.pathsep}{env['PATH']}"
    env |= {"BASE_SHA": shas[0], "GO_ACTION_ENV": "-x", "TMPDIR": str(tmp_path)}
    check = step("files", LINT_CHECK)
    status, errors = bash(check["run"], env, tmp_path)
    assert (status, errors.strip()) == (1, f"{judge} judged")
    assert check["if"] == "github.event_name != 'push'"
    assert "files" in ci()["jobs"]["conclusion"]["needs"]
