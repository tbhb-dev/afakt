# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Guard the release steps that publish the programs and their bundles."""

import os
import runpy
import subprocess
import tarfile
from pathlib import Path

import pytest
import yaml

PLATFORMS = ("linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64")
PROGRAMS = runpy.run_path("ci/release/bundle.py")["PROGRAMS"]
HYPERVISOR_LICENSES = (
    "LICENSE-cloud-hypervisor-Apache-2.0",
    "LICENSE-cloud-hypervisor-BSD-3-Clause",
)
# The folders of programs that prune.py knows a package for.
PACKAGES = ("afakt", "afakt-guest-init", "afakt-workload")
IDENTITY = (
    "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
)
STEP = "Publish and verify the signed platform bundles"
PACKAGES_STEP = "Publish command bundles and server"
FIRST_PUBLISHING_STEP = "Sign worker binaries before publication"
DIGEST = "sha256:" + "a" * 64

# The registry is a directory, and a signature covers only the bytes signed.
STUBS = {
    "go": 'echo "$STUB/gopath"',
    "docker": "cat >/dev/null",
    "sleep": 'echo "sleep $*" >>"$STUB/calls"',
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
  if [[ $* == *{{.digest}}* ]]; then echo "$DIGEST"; fi
elif (($(grep -c "^oras pull" "$STUB/calls") <= ${REFUSALS:-0})); then
  echo "Error response from registry: $4: ${REFUSAL:-not found}" >&2
  exit 1
else
  mkdir -p "$3"
  cp "$STUB"/registry/* "$3/"
fi
""",
}


# Stand-ins for the build: each program prints the version, and codesign notes what
# it signs. The guest's program is a target of its own name.
BUILD_STUBS = {
    "uname": 'echo "$SYSTEM"',
    "plutil": "echo true",
    "codesign": 'echo "$*" >>"$STUB/calls"',
    "bazel": """
for target; do
  case $target in
  --platforms=*windows*) suffix=.exe ;;
  //ci/release:release_cloud_hypervisor)
    dir=.bazel-bin/ci/release/cloud-hypervisor
    mkdir -p "$dir"
    touch "$dir"/cloud-hypervisor-linux_{amd64,arm64}
    touch "$dir"/LICENSE-cloud-hypervisor-{Apache-2.0,BSD-3-Clause}
    ;;
  //*)
    label=${target##*/} name=${target##*:}
    if [[ $target != *:* ]]; then name=$label; fi
    dir=.bazel-bin/cmd/${label%:*}/${name}_
    mkdir -p "$dir"
    printf '#!/bin/sh\necho v1\n' >"$dir/$name${suffix:-}"
    ;;
  esac
done
""",
}


def stand_in(folder: Path, stubs: dict[str, str]) -> None:
    for name, body in stubs.items():
        path = folder / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(f"#!/usr/bin/env bash\nset -e\n{body}\n")
        path.chmod(0o755)


def jobs() -> dict:
    workflow = yaml.safe_load(Path(".github/workflows/release.yml").read_text())
    return workflow["jobs"]


def steps() -> list[dict]:
    return jobs()["publish"]["steps"]


def publish(tmp_path: Path, step_name: str = STEP, **env: str) -> tuple[int, list[str]]:
    """Run one of the workflow's own publish steps on stand-in binaries."""
    work, stub = tmp_path / "work", tmp_path / "stub"
    for platform in PLATFORMS:
        suffix = ".exe" if platform.startswith("windows") else ""
        for program in PROGRAMS:
            path = work / "out" / program / f"{program}-{platform}{suffix}"
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(f"{program} {platform}")
    hypervisor = work / "out/cloud-hypervisor"
    hypervisor.mkdir()
    for platform in ("linux_amd64", "linux_arm64"):
        path = hypervisor / f"cloud-hypervisor-{platform}"
        path.write_text(f"hypervisor {platform}")
    for name in HYPERVISOR_LICENSES:
        (hypervisor / name).write_text(name)
    guest = work / "out/afakt-guest-init/afakt-guest-init-linux_amd64"
    guest.parent.mkdir()
    guest.write_text("guest")
    (work / "LICENSE").write_text("license")
    if step_name == PACKAGES_STEP:
        # The server's image has its own test, in test_push_built.py.
        script = work / "ci/release/push-built.sh"
        script.parent.mkdir(parents=True)
        script.write_text("#!/usr/bin/env bash\n")
        script.chmod(0o755)
    else:
        (work / "ci").symlink_to(Path("ci").resolve())
    stand_in(stub, STUBS)
    [step] = [step for step in steps() if step.get("name") == step_name]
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
            "DIGEST": DIGEST,
            **env,
        },
    )
    calls = stub / "calls"
    return result.returncode, calls.read_text().splitlines() if calls.exists() else []


@pytest.mark.parametrize("system", ["Linux", "Darwin"])
def test_the_build_makes_every_program(tmp_path: Path, system: str) -> None:
    stub, work = tmp_path / "stub", tmp_path / "work"
    stand_in(stub, BUILD_STUBS)
    (work / "cmd").mkdir(parents=True)
    (work / "cmd/afakt-workload").symlink_to(Path("cmd/afakt-workload").resolve())
    path = f"{stub}{os.pathsep}{os.environ['PATH']}"
    subprocess.run(
        ["bash", Path("ci/release/build.sh").resolve(), "v1"],
        cwd=work,
        check=True,
        env={**os.environ, "PATH": path, "STUB": str(stub), "SYSTEM": system},
    )
    made = {file.name for file in (work / "out").glob("*/*")}
    if system == "Linux":
        hosts = ("linux_amd64", "linux_arm64", "windows_amd64.exe")
        programs = {f"{name}-{host}" for name in PROGRAMS for host in hosts}
        assert made == (
            programs
            | {f"afakt-guest-init-{host}" for host in hosts[:2]}
            | {f"cloud-hypervisor-{host}" for host in hosts[:2]}
            | set(HYPERVISOR_LICENSES)
        )
        return
    assert made == {f"{name}-darwin_arm64" for name in PROGRAMS}
    calls = (stub / "calls").read_text().splitlines()
    signed = [Path(call.split()[-1]).name for call in calls if "vz.plist" in call]
    assert signed == [
        f"{name}-darwin_arm64"
        for name in ("afakt", "afakt-workload", "afakt-workload-next")
    ]


def test_the_signing_script_takes_every_program() -> None:
    script = Path("ci/release/macos-sign.sh").read_text()
    assert f"\nprograms=({' '.join(PROGRAMS)})\n" in script


def test_every_pushed_bundle_is_signed_and_verified(tmp_path: Path) -> None:
    code, calls = publish(tmp_path)
    assert code == 0
    files = sorted(f"afakt-{platform}.tar.gz" for platform in PLATFORMS)
    [push] = [call for call in calls if call.startswith("oras push")]
    layers = " ".join(
        f"{file}:application/gzip {file}.sigstore.json:application/json"
        for file in files
    )
    assert push == (
        "oras push --format go-template={{.digest}} "
        "--artifact-type application/vnd.tbhb.afakt.bundle.v1 "
        "--annotation "
        "org.opencontainers.image.source=https://github.com/tbhb-dev/afakt "
        f"ghcr.io/tbhb-dev/afakt-bundle:v0.1.0-dev.1_abcdef0 {layers}"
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


@pytest.mark.parametrize(
    ("refusals", "refusal", "waits", "passes"),
    [
        (0, "", [], True),
        (2, "not found", ["5", "15"], True),
        (9, "not found", ["5", "15", "30"], False),
        (1, "denied", [], False),
    ],
)
def test_the_check_waits_until_the_registry_serves_the_bundle(
    tmp_path: Path, refusals: int, refusal: str, waits: list[str], passes: bool
) -> None:
    code, calls = publish(tmp_path, REFUSALS=str(refusals), REFUSAL=refusal)
    assert (code == 0) is passes
    pulls = [call for call in calls if call.startswith("oras pull")]
    pull = f"oras pull -o pulled ghcr.io/tbhb-dev/afakt-bundle@{DIGEST}"
    assert pulls == [pull] * (len(waits) + 1)
    assert [call for call in calls if call.startswith("sleep")] == [
        f"sleep {wait}" for wait in waits
    ]
    assert any(call.startswith("cosign verify-blob") for call in calls) is passes


@pytest.mark.parametrize("platform", PLATFORMS)
def test_each_bundle_holds_every_program(tmp_path: Path, platform: str) -> None:
    assert publish(tmp_path)[0] == 0
    suffix = ".exe" if platform.startswith("windows") else ""
    expected = {
        program + suffix: (0o755, f"{program} {platform}") for program in PROGRAMS
    }
    expected["LICENSE"] = (0o644, "license")
    if platform.startswith("linux_"):
        expected["cloud-hypervisor"] = (0o755, f"hypervisor {platform}")
        expected.update({name: (0o644, name) for name in HYPERVISOR_LICENSES})
    with tarfile.open(tmp_path / f"stub/registry/afakt-{platform}.tar.gz") as archive:
        members = {
            member.name: (member.mode, archive.extractfile(member).read().decode())
            for member in archive
        }
    assert members == expected


def test_only_the_packages_that_prune_knows_are_pushed(tmp_path: Path) -> None:
    code, calls = publish(tmp_path, PACKAGES_STEP, SERVER_IMAGE_DIGEST="unused")
    assert code == 0
    pushed = [call.split()[2] for call in calls if call.startswith("oras push")]
    assert pushed == [
        f"ghcr.io/tbhb-dev/{name}:v0.1.0-dev.1_abcdef0" for name in PACKAGES
    ]


@pytest.mark.parametrize(
    ("digest", "layout", "refused"),
    [
        ("sha256:" + "0" * 64, True, False),
        ("", True, True),
        ("sha256:" + "0" * 64, False, True),
        ("", False, True),
    ],
)
def test_publish_needs_the_server_image(
    tmp_path: Path, digest: str, *, layout: bool, refused: bool
) -> None:
    if layout:
        (tmp_path / "runner/server-image/blobs").mkdir(parents=True)
    code, calls = publish(tmp_path, FIRST_PUBLISHING_STEP, SERVER_IMAGE_DIGEST=digest)
    assert (code != 0) == refused
    assert bool(calls) != refused


def test_the_server_image_is_required_before_anything_is_published() -> None:
    names = [step.get("name") or step["uses"].split("@")[0] for step in steps()]
    assert names[: names.index(FIRST_PUBLISHING_STEP)] == [
        "actions/checkout",
        "actions/download-artifact",
        "actions/download-artifact",
        "actions/download-artifact",
        "Sign and verify locally before publishing",
        "Set up cosign",
    ]


def test_a_rerun_can_use_and_replace_the_build_artifacts() -> None:
    uploads = {
        step["with"]["name"]: step["with"]
        for step in jobs()["build"]["steps"]
        if "upload-artifact" in step.get("uses", "")
    }
    binaries, server = uploads["binaries-${{ runner.os }}"], uploads["server-image"]
    assert server.get("retention-days") == binaries.get("retention-days")
    assert binaries["overwrite"]
    assert server["overwrite"]


def test_the_signing_job_hands_on_every_program() -> None:
    [upload] = [
        step["with"]
        for step in jobs()["sign"]["steps"]
        if "upload-artifact" in step.get("uses", "")
    ]
    assert upload["path"].split() == [
        f"out/{program}/{program}-darwin_arm64" for program in PROGRAMS
    ]
    assert upload["overwrite"]


def test_publish_takes_the_macos_programs_only_from_the_signing_job() -> None:
    workflow = yaml.safe_load(Path(".github/workflows/release.yml").read_text())
    assert "sign" in workflow["jobs"]["publish"]["needs"]
    downloads = [
        step["with"]["name"]
        for step in steps()
        if "download-artifact" in step.get("uses", "")
    ]
    assert downloads == ["binaries-Linux", "signed-macOS", "server-image"]


def test_the_tag_waits_for_the_bundles() -> None:
    names = [step.get("name") for step in steps()]
    tag = names.index("Push the signed tag after all uploads")
    assert names.index(STEP) < tag == len(names) - 1
    assert not any({"if", "continue-on-error"} & step.keys() for step in steps())
    assert ["push-tag.sh" in step.get("run", "") for step in steps()].count(True) == 1


def test_every_job_has_a_time_limit() -> None:
    prune = yaml.safe_load(Path(".github/workflows/prune.yml").read_text())["jobs"]
    # A job that calls a workflow can't have a limit of its own.
    called = {name for name, job in jobs().items() if "uses" in job}
    assert called == {"prune"}
    limited = [job for name, job in jobs().items() if name not in called]
    assert all("timeout-minutes" in job for job in [*limited, *prune.values()])
