# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the release step that signs and verifies the platform bundles."""

import os
import subprocess
from pathlib import Path

import yaml

PLATFORMS = ("linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64")
IDENTITY = (
    "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
)
STEP = "Publish and verify the signed platform bundles"

# The registry is a directory, and a signature covers only the bytes signed.
STUBS = {
    "go": 'echo "$STUB/gopath"',
    "cosign": """
echo "cosign $*" >>"$STUB/calls"
for file; do :; done
if [[ $1 == sign-blob ]]; then cp "$file" "$4"; else cmp "$3" "$file"; fi
""",
    "gopath/bin/oras": """
echo "oras $*" >>"$STUB/calls"
mkdir -p "$STUB/registry"
if [[ $1 == push ]]; then
  for arg; do
    file=${arg%%:application/*}
    if [[ -f $file ]]; then cp "$file" "$STUB/registry/"; fi
  done
  if [[ -n ${TAMPER:-} ]]; then echo >>"$STUB/registry/$TAMPER"; fi
else
  mkdir -p "$3"
  cp "$STUB"/registry/* "$3/"
fi
""",
}


def steps() -> list[dict]:
    workflow = yaml.safe_load(Path(".github/workflows/release.yml").read_text())
    return workflow["jobs"]["publish"]["steps"]


def publish(tmp_path: Path, **env: str) -> tuple[int, list[str]]:
    """Run the workflow's own bundle step on stand-in binaries."""
    work, stub = tmp_path / "work", tmp_path / "stub"
    for platform in PLATFORMS:
        suffix = ".exe" if platform.startswith("windows") else ""
        for name in ("afakt", "afakt-workload"):
            path = work / "out" / name / f"{name}-{platform}{suffix}"
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(f"{name} {platform}")
    (work / "LICENSE").write_text("license")
    (work / ".github").symlink_to(Path(".github").resolve())
    for name, body in STUBS.items():
        path = stub / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(f"#!/usr/bin/env bash\nset -e\n{body}\n")
        path.chmod(0o755)
    [step] = [step for step in steps() if step.get("name") == STEP]
    result = subprocess.run(
        ["bash", "-e", "-c", step["run"]],
        cwd=work,
        check=False,
        env={
            **os.environ,
            "PATH": f"{stub}{os.pathsep}{os.environ['PATH']}",
            "STUB": str(stub),
            "RUNNER_TEMP": str(tmp_path / "runner"),
            "GITHUB_STEP_SUMMARY": str(tmp_path / "summary"),
            "IMAGE": "v0.1.0-dev.1_abcdef0",
            **env,
        },
    )
    return result.returncode, (stub / "calls").read_text().splitlines()


def test_every_pushed_bundle_is_signed_and_verified(tmp_path: Path) -> None:
    code, calls = publish(tmp_path)
    assert code == 0
    files = sorted(f"afakt-{platform}.tar.gz" for platform in PLATFORMS)
    [push] = [call for call in calls if call.startswith("oras push")]
    layers = [
        f"{file}:application/gzip {file}.sigstore.json:application/json"
        for file in files
    ]
    # The whole call, so a lost annotation or a changed media type fails.
    assert push == (
        "oras push --artifact-type application/vnd.tbhb.afakt.bundle.v1 "
        "--annotation "
        "org.opencontainers.image.source=https://github.com/tbhb-dev/afakt "
        f"ghcr.io/tbhb-dev/afakt-bundle:v0.1.0-dev.1_abcdef0 {' '.join(layers)}"
    )
    served = sorted(path.name for path in (tmp_path / "stub/registry").iterdir())
    assert served == sorted(files + [f"{file}.sigstore.json" for file in files])
    signed = calls[: calls.index(push)]
    verified = calls[calls.index(push) :]
    for file in files:
        assert f"cosign sign-blob --yes --bundle {file}.sigstore.json {file}" in signed
        assert (
            f"cosign verify-blob --bundle pulled/{file}.sigstore.json "
            f"--certificate-identity {IDENTITY} --certificate-oidc-issuer "
            f"https://token.actions.githubusercontent.com pulled/{file}"
        ) in verified
    assert publish(tmp_path / "bad", TAMPER="afakt-linux_amd64.tar.gz")[0] != 0


def test_the_tag_waits_for_the_bundles() -> None:
    names = [step.get("name") for step in steps()]
    tag = names.index("Push the signed tag after all uploads")
    assert names.index(STEP) < tag == len(names) - 1
    assert not any({"if", "continue-on-error"} & step.keys() for step in steps())
    assert ["git push" in step.get("run", "") for step in steps()].count(True) == 1


def test_the_macos_job_runs_the_bundle_test_that_the_change_reaches() -> None:
    jobs = yaml.safe_load(Path(".github/workflows/ci.yml").read_text())["jobs"]
    [choose] = [s for s in jobs["choose"]["steps"] if s.get("id") == "choose"]
    assert " bundle " in choose["run"]
    assert jobs["choose"]["outputs"]["bundle"] == "${{ steps.choose.outputs.bundle }}"
    runs = [s.get("run", "") for s in jobs["binary"]["steps"]]
    # A push skips the choice, so its empty output must run the test.
    assert any(
        "${{ runner.os == 'macOS' && needs.choose.outputs.bundle != 'false' && "
        "'//test/e2e/bundle:bundle_test' || '' }}" in run
        for run in runs
    )
