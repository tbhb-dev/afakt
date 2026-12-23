# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the comparison base for each CI event and the boot test's signed image."""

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
    'python3 .github/release/prune_bases.py "$IMAGE"',
    "if [[ -f $RUNNER_TEMP/vm-base/version ]]; then",
    'read -r version < "$RUNNER_TEMP/vm-base/version"',
    'echo "version=$version" >> "$GITHUB_OUTPUT"',
    "fi",
    "arch=${IMAGE##*-}",
    "digest=$(",
    'cd "$RUNNER_TEMP/vm-base/signed"',
    (
        "oras push --format 'go-template={{.digest}}' "
        '"ghcr.io/tbhb-dev/afakt-$IMAGE:$VERSION" \\'
    ),
    '"$arch.tar:application/vnd.afakt.vm.v1.tar"',
    ")",
    (
        '.github/release/sign-image.sh "ghcr.io/tbhb-dev/afakt-$IMAGE" '
        '"$digest" "$VERSION"'
    ),
    ".github/release/require-private.sh afakt-workload-alpine",
    (
        ".github/release/sign-image.sh ghcr.io/tbhb-dev/afakt-workload-alpine "
        '"$DIGEST" "$VERSION"'
    ),
    "python3 .github/release/prune_bases.py workload-alpine",
}
SIGNING_SCRIPTS = {
    "bundle.py",
    "prune.py",  # prune_bases.py imports it.
    "prune_bases.py",
    "push-built.sh",
    "require-private.sh",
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
        "macos-cgo-test.sh",
        "xcodebuild",
    },
    "release.yml:publish": {"docker buildx", "go install"},
    # Compiles a pinned OpenSSL to check the module signatures.
    "base-images.yml:vm-base-publish": {
        'openssl=$(.github/release/openssl4.sh "$RUNNER_TEMP/openssl")',
        (
            "PATH=$openssl:$PATH .github/release/prepare-vm-base.sh publish "
            '"$RUNNER_TEMP/vm-base" \\'
        ),
        '"$RUNNER_TEMP/signed/modules-${IMAGE##*-}"',
    },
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
            "with-btf-tools.sh arm64 build //images/vm-base:arm64\n",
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
    assert set(signers) == {"publish", "vm-base-publish", "workload-sign"}
    for job in signers.values():
        assert "github.ref == 'refs/heads/main'" in job["if"]
        assert job["environment"] == "image-signing"
        runs = "".join(step.get("run", "") for step in job["steps"])
        # Only sign-image.sh moves latest, after it verifies.
        assert ".github/release/sign-image.sh" in runs
        assert "latest" not in runs


def test_images_with_agents_leave_a_job_only_by_the_push() -> None:
    # No step that uploads an artifact or a cache is among these.
    allowed = {
        "actions/checkout",
        "bazel-contrib/setup-bazel",
        "oras-project/setup-oras",
        "sigstore/cosign-installer",
    }
    named = set()
    for path in Path(".github/workflows").glob("*.y*ml"):
        for name, job in yaml.safe_load(path.read_text())["jobs"].items():
            steps = job.get("steps", [])
            if not any("workload-alpine" in step.get("run", "") for step in steps):
                continue
            named.add(f"{path.name}:{name}")
            for step in steps:
                if action := step.get("uses", "").split("@")[0]:
                    assert action in allowed, f"{name} uses {action}"
                if action == "bazel-contrib/setup-bazel":
                    assert "with" not in step, f"{name} may cache what it builds"
    # A new job that handles these images has to be added here.
    assert named == {
        f"base-images.yml:workload-{job}" for job in ("test", "push", "sign")
    }


def test_images_with_agents_are_pushed_only_to_a_private_package() -> None:
    jobs = yaml.safe_load(Path(".github/workflows/base-images.yml").read_text())["jobs"]
    for name in ("workload-push", "workload-sign"):
        run = "".join(step.get("run", "") for step in jobs[name]["steps"])
        push = "push-built.sh" if name == "workload-push" else "sign-image.sh"
        assert run.index("require-private.sh") < run.index(push)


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
