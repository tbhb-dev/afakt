# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the base for each CI event, the scan of new commits, and the signed image."""

import re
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
                    "test": "//images/workload-alpine:version_amd64_test",
                },
                {
                    "runner": "ubuntu-26.04-arm",
                    "test": "//images/workload-alpine:version_arm64_v8_test",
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
    assert "workload-alpine" not in text, name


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
        ("jobs:\n", "# ghcr.io/tbhb-dev/afakt-workload-alpine\njobs:\n"),
        ("jobs:\n", "# //images/workload-alpine:version_amd64_test\njobs:\n"),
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
            "run: bazel test //images/workload-alpine:version_amd64_test\n",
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
