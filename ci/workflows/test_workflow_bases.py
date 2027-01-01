# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard CI's bases, the scan of new commits, the signed image and the split lint."""

import json
import os
import re
import subprocess
from pathlib import Path
from typing import Any, NamedTuple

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
    'repo="ghcr.io/tbhb-dev/afakt-${IMAGE/vm-base-next-/vm-base-}"',
    "digest=$(",
    'cd "$RUNNER_TEMP/vm-base/signed"',
    "oras push --format 'go-template={{.digest}}' \"$repo:$VERSION\" \\",
    '"$target.tar:application/vnd.afakt.vm.v1.tar"',
    ")",
    'ci/release/sign-image.sh "$repo" "$digest" "$VERSION"',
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
        'openssl=$(ci/release/openssl4.sh "$RUNNER_TEMP/openssl")',
        (
            "PATH=$openssl:$PATH ci/release/prepare-vm-base.sh publish "
            '"$RUNNER_TEMP/vm-base" \\'
        ),
        '"$RUNNER_TEMP/signed/modules-${IMAGE#vm-base-}"',
    },
}
# Bytes a second, and for how many seconds, before Git ends a slow fetch.
CHECKOUT_LIMIT = {
    "GIT_HTTP_LOW_SPEED_LIMIT": "500000",
    "GIT_HTTP_LOW_SPEED_TIME": "20",
}
# The whole job that tests the image with the agents, without the actions' pins.
AGENT_JOB: dict[str, Any] = {
    "name": "Test the agents' image (${{ matrix.runner }})",
    "needs": "choose",
    "if": "${{ !cancelled() && needs.choose.outputs.agents != 'false' }}",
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
            "id": "checkout",
            "continue-on-error": True,
            "uses": "actions/checkout",
            "env": CHECKOUT_LIMIT,
            "with": {"persist-credentials": False},
        },
        {
            "name": "Check out the repository without a limit",
            "if": "steps.checkout.outcome == 'failure'",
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
                "//images/base-ubuntu:af_arm64_v8_test "
                # The workload proxy's sandbox has other system calls on arm64.
                "//internal/modules/workloads/internal/osdrivers/linux/"
                "proxysandbox:proxysandbox_test "
                "//internal/modules/workloads/internal/adapters/"
                "supervisor:supervisor_test' || '' }} \"$TEST\""
            ),
        },
    ],
}
# These two build in too many lines to list, so only known build tools are named.
BUILD_TOOLS_ONLY = {"ci.yml:binary", "release.yml:publish"}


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


def is_checkout(step: dict[str, Any]) -> bool:
    return step.get("uses", "").startswith("actions/checkout@")


def test_every_checkout_gives_up_on_a_slow_connection() -> None:
    first = {
        name: next(s for s in job["steps"] if is_checkout(s))
        for name, job in ci()["jobs"].items()
        if any(is_checkout(s) for s in job["steps"])
    }
    assert first
    assert [name for name, s in first.items() if s.get("env") != CHECKOUT_LIMIT] == []


def test_a_checkout_that_gave_up_gets_a_last_try_without_a_limit() -> None:
    for name, job in ci()["jobs"].items():
        steps = job["steps"]
        checkouts = [i for i, s in enumerate(steps) if is_checkout(s)]
        # The last job fetches almost nothing.
        if not checkouts or name == "conclusion":
            continue
        at, again = checkouts
        first, last = steps[at], steps[again]
        assert again == at + 1, name
        assert first["id"] == "checkout", name
        assert first["continue-on-error"] is True, name
        assert last["if"] == "steps.checkout.outcome == 'failure'", name
        assert "env" not in last, name
        assert "continue-on-error" not in last, name
        assert (last["uses"], last["with"]) == (first["uses"], first["with"]), name


def test_the_last_job_fetches_only_its_action() -> None:
    # Every other job has passed by then, and a slow checkout would lose them all.
    checkout = step("conclusion", "Check out the repository")["with"]
    action = step("conclusion", "Require successful checks")["uses"]
    assert checkout["sparse-checkout"] == action.removeprefix(".") + "/"
    assert checkout["sparse-checkout-cone-mode"] is False


@pytest.mark.parametrize("event", ["pull_request", "merge_group", "push"])
def test_the_other_jobs_all_count(event: str) -> None:
    jobs = ci()["jobs"]
    assert set(jobs) - set(jobs["conclusion"]["needs"]) == {
        "cancel-dropped",
        "conclusion",
        # A failed deletion must not fail the run.
        "delete-replaced-caches",
    }
    assert conclude(event, {}) == 0
    assert conclude(event, {"checks": {"result": "skipped"}}) == 1


def test_only_a_pull_request_leaves_jobs_to_its_merge_group() -> None:
    assert step("choose", "Choose the jobs")["env"] == {
        "OWN_FILES_ONLY": "${{ github.event_name == 'pull_request' }}"
    }
    skippable = step("conclusion", "Require successful checks")["with"]["skippable"]
    chosen = {
        name for name, job in ci()["jobs"].items() if job.get("needs") == "choose"
    }
    assert chosen == {"binary", "arm-image", "agent-image"}
    for name in chosen:
        assert re.search(
            rf"needs\.choose\.outputs\.\w+ == 'false' && '{name}'", skippable
        )


def test_checks_asks_for_every_choice_that_it_reads() -> None:
    # A choice that nothing asks for is never true, and its step would never run.
    asked = step("checks", "Choose whether to test the launcher and boot a guest")
    used = re.findall(r"steps\.choose\.outputs\.(\w+)", str(ci()["jobs"]["checks"]))
    assert "amd64_image" in used
    assert set(used) <= set(asked["run"].split())


@pytest.mark.parametrize("event", ["pull_request", "merge_group", "push"])
@pytest.mark.parametrize("name", ["lint", "docs"])
@pytest.mark.parametrize("result", ["failure", "cancelled", "skipped", "abandoned"])
def test_a_job_beside_the_tests_must_pass(event: str, name: str, result: str) -> None:
    assert "if" not in ci()["jobs"][name]
    assert conclude(event, {name: {"result": result}}) == 1


def run_bazel(
    tmp_path: Path,
    where: tuple[str, str],
    selection: list[str] | None,
    status: int = 0,
    matrix: dict[str, str] | None = None,
) -> tuple[int, list[str]]:
    """Run a job's step that builds and tests, with a stand-in for Bazel.

    Without a selection, it's a push to main. Return the step's status and the
    patterns that Bazel got.
    """
    tmp_path.mkdir(exist_ok=True)
    (tmp_path / "bazel").write_text(
        "#!/usr/bin/env bash\n[[ $1 != run ]] || { echo only:a; exit; }\n"
        "for arg; do [[ $arg != --target_pattern_file=* ]] || "
        'cp "${arg#*=}" got; done\n'
        "[[ -f got ]] || printf '%s\\n' \"$@\" | sed '1,/^--$/d' >got\n"
        "printf '%s\\n' \"$@\" >all\n"
        f"exit {status}\n"
    )
    (tmp_path / "bazel").chmod(0o755)
    targets = "".join(f"{label}\n" for label in selection or [])
    (tmp_path / "targets").write_text(targets)
    workflow_env = ci()["env"]
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "GITHUB_EVENT_NAME": "push" if selection is None else "pull_request",
        "GO_ACTION_ENV": "--action_env=GOPROXY=off",
        "OUTPUTS": "--remote_download_outputs=all",
        "LINT_TARGETS": workflow_env["LINT_TARGETS"],
        "DOCS_TARGETS": workflow_env["DOCS_TARGETS"],
        "VET_TARGETS": workflow_env["VET_TARGETS"],
        "RUNNER_TEMP": str(tmp_path),
        "TARGETS": str(tmp_path / "targets"),
    }
    run = re.sub(
        r"\$\{\{ env\.(\w+) \}\}",
        lambda name: workflow_env[name[1]],
        step(*where)["run"],
    )
    # As in Actions, a value that a machine's matrix doesn't set is empty.
    run = re.sub(
        r"\$\{\{ matrix\.(\w+) \}\}",
        lambda name: (matrix or {}).get(name[1], ""),
        run,
    )
    code = bash(run, env, tmp_path)[0]
    return code, (tmp_path / "got").read_text().splitlines()


def vet_targets(tmp_path: Path, selection: list[str] | None) -> list[str]:
    """List what the machines of the job `vet` test, one after another."""
    matrix = ci()["jobs"]["vet"]["strategy"]["matrix"]
    # An `include` entry adds its values to the machine for its system.
    machines = {system: {"system": system} for system in matrix["system"]}
    for extra in matrix["include"]:
        machines[extra["system"]] |= extra
    return [
        target
        for system, machine in machines.items()
        for target in run_bazel(tmp_path / system, VET, selection, matrix=machine)[1]
    ]


TESTS = ("checks", "Build and test affected targets")
LINT = ("lint", "Lint Go code")
DOCS = ("docs", "Build and test the docs")
VET = ("vet", "Vet the code for another system")


@pytest.mark.parametrize(
    "selection", [["//:golangci_lint_test", "//a:a_test"], [], ["//..."]]
)
def test_no_target_falls_between_the_jobs(tmp_path: Path, selection: list[str]) -> None:
    lint = run_bazel(tmp_path / "lint", LINT, selection)
    docs = run_bazel(tmp_path / "docs", DOCS, selection)
    vet = vet_targets(tmp_path, selection)
    assert "//:golangci_lint_test" in lint[1]
    assert "//docs/..." in docs[1]
    assert "//:nogo_windows_amd64_test" in vet
    assert "//:golangci_lint_linux_arm64_test" in vet
    assert "_LINT_PACKAGES=only:a\n" in (tmp_path / "lint/all").read_text()
    others = [f"-{target}" for target in lint[1] + docs[1] + vet]
    got = run_bazel(tmp_path / "tests", TESTS, selection)
    assert got == (0, [*selection, *others])


def test_main_tests_every_target_in_one_of_the_jobs(tmp_path: Path) -> None:
    lint = run_bazel(tmp_path / "lint", LINT, None)
    docs = run_bazel(tmp_path / "docs", DOCS, None)
    vet = vet_targets(tmp_path, None)
    assert "//:golangci_lint_test" in lint[1]
    assert "--repo_env=AFAKT_LINT_PACKAGES=all" in (
        (tmp_path / "lint/all").read_text().splitlines()
    )
    others = [f"-{target}" for target in lint[1] + docs[1] + vet]
    fetched = run_bazel(
        tmp_path / "fetch", ("checks", "Fetch external build and test tools"), None
    )
    assert fetched == (0, ["//...", *others])
    got = run_bazel(tmp_path / "tests", ("checks", "Run all tests"), None)
    assert got == (0, ["//...", *others])


def test_other_system_targets_stay_out_of_pr_selection_and_fail_on_main(
    tmp_path: Path,
) -> None:
    workflow = ci()
    vet = vet_targets(tmp_path, None)
    assert set(vet) == set(workflow["env"]["VET_TARGETS"].split())
    select = step("checks", "Select affected targets")["with"]
    assert select["query"] == "//... except set(${{ env.VET_TARGETS }})"
    assert workflow["jobs"]["vet"]["if"] == "github.event_name == 'push'"
    assert conclude("push", {"vet": {"result": "failure"}}) == 1
    assert conclude("pull_request", {"vet": {"result": "skipped"}}) == 0
    assert conclude("merge_group", {"vet": {"result": "skipped"}}) == 0


DISK_JOBS = [("ci.yml", name) for name in ("checks", "lint", "docs")]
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
    caches = [
        used
        for action in ("remote-cache", "save-disk-cache")
        for used in action_steps(action)
        if used.get("uses", "").startswith("actions/cache/")
    ]
    restore, *lookups, save = (cache["with"] for cache in caches)
    assert restore["key"] == save["key"]
    # Only with this on both sides can a Linux job find the Windows cache.
    assert restore["enableCrossOsArchive"] is save["enableCrossOsArchive"] is True
    assert [lookup["restore-keys"] for lookup in lookups] == [
        "bazel-disk-macOS-",
        "bazel-disk-Windows-",
    ]
    for cache, lookup in zip(caches[1:], lookups, strict=False):
        assert lookup["key"] == lookup["restore-keys"] + "${{ github.sha }}"
        # A lookup with another path finds nothing, and the job passes anyway.
        assert lookup["path"] == save["path"] == restore["path"]
        # A real restore would put these files into the cache that gets saved next.
        assert lookup["lookup-only"] is True
        # On a Mac, it would keep the old cache in use, too.
        assert cache["if"] == "runner.os == 'Linux'"


def action_steps(name: str) -> list[dict[str, Any]]:
    path = Path(".github/actions", name, "action.yml")
    return yaml.safe_load(path.read_text())["runs"]["steps"]


class DiskRun(NamedTuple):
    """A job's run, with its disk cache in files of 1 MiB."""

    system: str
    passed: str
    restored: int
    used: int  # Of the restored files. The run uses each one that it adds.
    added: int


def run_disk_cache(tmp_path: Path, run: DiskRun) -> int:
    """Restore the files, add new ones, and save. Return how many files stay."""
    disk = tmp_path / ".cache/bazel-disk"
    disk.mkdir(parents=True)
    # Git's Bash on Windows has cygpath, which gets the option and the path.
    for tool, script in (("bazel", ""), ("cygpath", 'echo "$2"\n')):
        (tmp_path / tool).write_text(f"#!/bin/sh\n{script}")
        (tmp_path / tool).chmod(0o755)
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "HOME": str(tmp_path),
        "RUNNER_TEMP": str(tmp_path),
        "RUNNER_OS": run.system,
        "GITHUB_OUTPUT": str(tmp_path / "output"),
        "PASSED": run.passed,
    }
    for part in range(run.restored):
        (disk / f"old{part:02}").write_bytes(os.urandom(1 << 20))
    [use] = [
        s for s in action_steps("remote-cache") if s["name"] == "Use the disk cache"
    ]
    assert bash(use["run"], env) == (0, "")
    start = (tmp_path / "bazel-disk-start").stat().st_mtime
    for part in range(run.added):
        (disk / f"new{part:02}").write_bytes(os.urandom(1 << 20))
    for file in disk.iterdir():
        unused = file.name.startswith("old") and int(file.name[3:]) >= run.used
        os.utime(file, (start - 60, start - 60) if unused else (start + 60, start + 60))
    # As `shell: bash` runs it, a failure inside a pipe fails the step.
    save = "set -o pipefail\n" + action_steps("save-disk-cache")[0]["run"]
    assert bash(save, env) == (0, "")
    return len(list(disk.iterdir()))


@pytest.mark.parametrize(
    ("run", "saved"),
    [
        pytest.param(DiskRun("Linux", "true", 40, 40, 1), False, id="little-new"),
        pytest.param(DiskRun("Linux", "true", 40, 40, 4), True, id="enough-new"),
        pytest.param(DiskRun("Linux", "true", 0, 0, 4), True, id="nothing-restored"),
        pytest.param(DiskRun("Linux", "true", 0, 0, 0), False, id="nothing-at-all"),
        pytest.param(DiskRun("Linux", "false", 0, 0, 0), False, id="failed-empty"),
        pytest.param(DiskRun("Linux", "true", 40, 0, 0), False, id="used-nothing"),
        pytest.param(
            DiskRun("Linux", "false", 40, 0, 0), False, id="failed-used-nothing"
        ),
        pytest.param(DiskRun("Linux", "false", 40, 30, 4), True, id="failed-late"),
        pytest.param(
            DiskRun("Linux", "false", 40, 30, 1), False, id="failed-late-little-new"
        ),
        pytest.param(DiskRun("Linux", "false", 40, 8, 4), False, id="failed-early"),
        pytest.param(DiskRun("macOS", "true", 40, 40, 1), True, id="macos-little-new"),
        pytest.param(DiskRun("macOS", "true", 0, 0, 0), False, id="macos-empty"),
        pytest.param(
            DiskRun("macOS", "false", 0, 0, 0), False, id="macos-failed-empty"
        ),
        pytest.param(
            DiskRun("macOS", "false", 40, 8, 4), False, id="macos-failed-early"
        ),
        pytest.param(
            DiskRun("Windows", "true", 40, 40, 1), True, id="windows-little-new"
        ),
        pytest.param(DiskRun("Windows", "true", 0, 0, 0), False, id="windows-empty"),
        pytest.param(
            DiskRun("Windows", "false", 0, 0, 0), False, id="windows-failed-empty"
        ),
        pytest.param(
            DiskRun("Windows", "false", 40, 8, 4), False, id="windows-failed-early"
        ),
    ],
)
def test_a_disk_cache_gets_saved_only_when_it_is_worth_it(
    tmp_path: Path, run: DiskRun, *, saved: bool
) -> None:
    assert run_disk_cache(tmp_path, run) == run.used + run.added
    assert (tmp_path / "output").exists() == saved


@pytest.mark.parametrize(
    ("restored_kb", "used_kb", "passed"),
    [
        pytest.param(0, 0, "false", id="empty-subdirs-failed"),
        pytest.param(0, 0, "true", id="empty-subdirs-passed"),
        pytest.param(512, 4, "false", id="sub-mb-failed-shrink"),
    ],
)
def test_save_disk_cache_rejects_empty_subdirs_and_sub_mb_shrink(
    tmp_path: Path, restored_kb: int, used_kb: int, passed: str
) -> None:
    disk = tmp_path / ".cache/bazel-disk"
    (disk / "ac/00").mkdir(parents=True)
    (disk / "cas/00").mkdir(parents=True)
    (tmp_path / "bazel").write_text("#!/bin/sh\n")
    (tmp_path / "bazel").chmod(0o755)
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "HOME": str(tmp_path),
        "RUNNER_TEMP": str(tmp_path),
        "RUNNER_OS": "Linux",
        "GITHUB_OUTPUT": str(tmp_path / "output"),
        "PASSED": passed,
    }
    if restored_kb:
        (disk / "ac/00/old").write_bytes(os.urandom(restored_kb << 10))
    [use] = [
        s for s in action_steps("remote-cache") if s["name"] == "Use the disk cache"
    ]
    assert bash(use["run"], env) == (0, "")
    start = (tmp_path / "bazel-disk-start").stat().st_mtime
    if restored_kb:
        os.utime(disk / "ac/00/old", (start - 60, start - 60))
    if used_kb:
        (disk / "cas/00/new").write_bytes(os.urandom(used_kb << 10))
        os.utime(disk / "cas/00/new", (start + 60, start + 60))
    save = "set -o pipefail\n" + action_steps("save-disk-cache")[0]["run"]
    assert bash(save, env) == (0, "")
    assert not (tmp_path / "output").exists()


def test_main_deletes_replaced_caches_after_the_jobs_that_save_them() -> None:
    jobs = ci()["jobs"]
    job = jobs["delete-replaced-caches"]
    assert job["if"] == (
        "${{ !cancelled() && github.event_name == 'push' && "
        "github.ref == 'refs/heads/main' }}"
    )
    saving = {name for workflow, name in DISK_JOBS if workflow == "ci.yml"}
    assert set(job["needs"]) == saving
    assert job["continue-on-error"] is True
    # It runs main's action and nothing else, so no cache and no other code.
    used = [step["uses"].split("@")[0] for step in job["steps"]]
    assert used == [
        "actions/checkout",
        "actions/checkout",
        "./.github/actions/delete-replaced-caches",
    ]
    assert all("ref" not in step.get("with", {}) for step in job["steps"])


def test_only_the_deleting_job_gained_a_permission() -> None:
    workflow = ci()
    assert workflow["permissions"] == {"contents": "read"}
    deletes = {"actions": "write", "contents": "read"}
    assert {
        name: job["permissions"]
        for name, job in workflow["jobs"].items()
        if "permissions" in job
    } == {
        "choose": {"actions": "read", "checks": "read", "contents": "read"},
        "binary": {"contents": "read", "id-token": "write"},
        "arm-image": {"contents": "read"},
        "agent-image": {"contents": "read"},
        "delete-replaced-caches": deletes,
        "cancel-dropped": deletes,
    }
    # No job of another workflow may delete caches.
    writers = set()
    for path in Path(".github/workflows").glob("*.y*ml"):
        other = yaml.safe_load(path.read_text())
        for name, job in other["jobs"].items():
            rights = job.get("permissions", other.get("permissions", {}))
            if rights == "write-all" or (
                isinstance(rights, dict) and rights.get("actions") == "write"
            ):
                writers.add((path.name, name))
    assert writers == {
        ("ci.yml", "cancel-dropped"),
        ("ci.yml", "delete-replaced-caches"),
    }


# Lists the caches from a file, a page at a time, and records the deletions.
CACHES_GH = """#!/usr/bin/env bash
set -eu
list='repos/o/r/actions/caches?ref=refs/heads/main&key=bazel-disk-&per_page=100'
case "$*" in
"api --paginate --slurp $list") exec cat "$FAKE/pages" ;;
"api --method DELETE repos/o/r/actions/caches/"*)
  id=${4##*/}
  [[ $id != "${REFUSE:-}" ]] || exit 1
  echo "$id" >>"$FAKE/deleted" ;;
*) exit 2 ;;
esac
"""


def cache(
    number: int,
    kind: str,
    day: int,
    *,
    size_in_bytes: int = 100 << 20,
    **other: str,
) -> dict[str, Any]:
    """Name the fields that the action reads from a listed cache."""
    return {
        "id": number,
        "key": f"bazel-disk-{kind}-{number:040x}",
        "ref": "refs/heads/main",
        "created_at": f"2026-12-{day:02}T04:00:00.5Z",
        "size_in_bytes": size_in_bytes,
    } | other


def delete_caches(
    tmp_path: Path, pages: list[list[dict[str, Any]]] | None, refuse: str = ""
) -> tuple[list[int], str]:
    """Run the action. Return what it deleted and what it said."""
    (tmp_path / "gh").write_text(CACHES_GH)
    (tmp_path / "gh").chmod(0o755)
    if pages is not None:
        answer = [{"actions_caches": page} for page in pages]
        (tmp_path / "pages").write_text(json.dumps(answer))
    env = {
        "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}",
        "FAKE": str(tmp_path),
        "GITHUB_REPOSITORY": "o/r",
        "REFUSE": refuse,
    }
    [only] = action_steps("delete-replaced-caches")
    # As `shell: bash` runs it.
    done = subprocess.run(
        ["bash", "-eo", "pipefail", "-c", only["run"]],
        env=env,
        check=True,
        capture_output=True,
        text=True,
        timeout=30,
    )
    log = tmp_path / "deleted"
    deleted = log.read_text().split() if log.exists() else []
    return sorted(map(int, deleted)), done.stdout


CACHES = [
    [
        cache(1, "linux-x64", 3),
        cache(2, "linux-x64", 9),
        cache(3, "lint", 2),
        cache(4, "docs", 8),
        cache(5, "docs", 7),
        cache(6, "macOS", 1),
        cache(7, "Windows", 4),
        cache(8, "Windows", 5),
    ],
    [
        # A later page holds older and newer ones of the same kinds.
        cache(9, "linux-x64", 6),
        cache(10, "docs", 9),
        # Other refs, however old or new, and other keys stay.
        cache(11, "macOS", 9, ref="refs/heads/topic"),
        cache(12, "linux-x64", 1, ref="refs/pull/7/merge"),
        cache(13, "linux-arm64", 1),
        cache(14, "linux-arm64", 2),
        cache(15, "lint", 1, key="setup-bazel-lint-1"),
        cache(16, "lint", 2, key="old-bazel-disk-lint-1"),
    ],
]


def test_only_the_newest_cache_of_each_kind_stays(tmp_path: Path) -> None:
    deleted, said = delete_caches(tmp_path, CACHES)
    # The one lint and the one macOS cache of main stay.
    assert deleted == [1, 4, 5, 7, 9]
    assert said.count("Deleted bazel-disk-") == len(deleted)


def test_a_tiny_or_empty_cache_never_replaces_the_last_good_one(
    tmp_path: Path,
) -> None:
    pages = [
        [
            # Today's case: a newer 231-byte cache must not delete the good one.
            cache(1, "linux-x64", 1, size_in_bytes=5 << 30),
            cache(2, "linux-x64", 2, size_in_bytes=231),
            # Only the newest good cache stays; older good and newer tiny go.
            cache(3, "docs", 1, size_in_bytes=600 << 20),
            cache(4, "docs", 2, size_in_bytes=640 << 20),
            cache(5, "docs", 3, size_in_bytes=1 << 20),
            # Without any good cache, all tiny ones are deleted.
            cache(6, "lint", 1, size_in_bytes=228),
            cache(7, "lint", 2, size_in_bytes=231),
        ]
    ]
    deleted, _ = delete_caches(tmp_path, pages)
    assert deleted == [2, 3, 5, 6, 7]


def test_a_refused_deletion_warns_and_the_others_go_on(tmp_path: Path) -> None:
    deleted, said = delete_caches(tmp_path, CACHES, refuse="5")
    assert deleted == [1, 4, 7, 9]
    assert "::warning::couldn't delete bazel-disk-docs-" in said


def test_a_failed_listing_warns_and_deletes_nothing(tmp_path: Path) -> None:
    deleted, said = delete_caches(tmp_path, None)
    assert deleted == []
    assert "::warning::can't list the caches" in said


def test_no_caches_are_nothing_to_delete(tmp_path: Path) -> None:
    assert delete_caches(tmp_path, [[]]) == ([], "")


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


@pytest.mark.parametrize("job", ["checks", "lint", "choose"])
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
    # A fetch uses no results, so main's can overlap with the caches.
    first = next(s for s in steps if re.search("bazel (?!fetch)", s.get("run", "")))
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
        for step in workflow["jobs"]["lint"]["steps"]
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
    # The cache answers, over a direct connection, and no fetch runs.
    for tool, answer in {
        "curl": "echo pong from cache",
        "tailscale": "echo pong from cache",
        "pgrep": "exit 1",
    }.items():
        (tmp_path / tool).write_text(f"#!/bin/sh\n{answer}\n")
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
    # Without this line, the preset of the rules' smoke tests turns uploads on.
    assert ("common:ci --noremote_upload_local_results\n" in options) != uploads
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
            "bazel build //images/vm-base:arm64 //images/vm-base:next-arm64 ",
            "sign-test-vm-base.sh sign",
        )
    )
    assert key < build < sign
    # A failed signing keeps its key, so the trap comes before the first one.
    trap = 'trap \'rm -rf "$RUNNER_TEMP/test-key" "$RUNNER_TEMP/next-test-key"\' EXIT'
    assert run.index(trap) < key
    # Signing deletes its key, so each image needs a key folder of its own.
    signed = re.findall(r'sign-test-vm-base\.sh sign \\\n *"([^"]+)" "([^"]+)"', run)
    assert [Path(tar).name for _, tar in signed] == ["arm64.tar", "next-arm64.tar"]
    assert len({key for key, _ in signed}) == len(signed)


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
    for name in ("vm-base-build", "vm-base-publish"):
        targets = [
            entry["target"]
            for entry in workflow["jobs"][name]["strategy"]["matrix"]["include"]
        ]
        assert targets == [
            "amd64",
            "arm64",
            "hyperv-amd64",
            "next-amd64",
            "next-hyperv-amd64",
            "next-arm64",
        ]


def test_a_push_waits_for_the_images_before_it() -> None:
    # select-image.sh compares with `latest`, so it has to run after the last publish.
    workflow = yaml.safe_load(Path(".github/workflows/base-images.yml").read_text())
    turns = {"group": "base-images", "cancel-in-progress": False}
    assert workflow["concurrency"] == turns


def test_pruning_images_deletes_what_it_lists() -> None:
    workflow = yaml.safe_load(Path(".github/workflows/prune-images.yml").read_text())
    assert workflow[True] == {"schedule": [{"cron": "27 * * * *"}]}
    assert workflow["permissions"] == {}
    (job,) = workflow["jobs"].values()
    assert job["if"] == "github.repository == 'tbhb-dev/afakt'"
    assert job["concurrency"] == "prune-images"
    assert job["permissions"] == {
        "contents": "read",
        "packages": "write",
        "pull-requests": "read",
    }
    run = job["steps"][-1]["run"]
    assert run.endswith("\npython3 ci/release/prune_bases.py\n")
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
            "VET_TARGETS",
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
