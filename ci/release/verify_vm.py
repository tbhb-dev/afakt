#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Check the modules in the actual vm-base archive against its kernel's certificate."""

import gzip
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory

MARKER = b"~Module signature appended~\n"
HEADER = b"\x00\x00\x02" + bytes(5)


def run(*args: str | Path, data: bytes = b"", cwd: Path | None = None) -> bytes:
    return subprocess.check_output(args, input=data, cwd=cwd)  # noqa: S603 - fixed tools on the release runner


def verify_module(module: Path, cert: Path, work: Path) -> None:
    # Linux appends detached CMS, struct module_signature and the magic marker.
    raw = module.read_bytes()
    body = raw.removesuffix(MARKER)
    size = int.from_bytes(body[-4:], "big")
    if body == raw or body[-12:-4] != HEADER or not 0 < size < len(body) - 12:
        sys.exit(f"Missing or invalid module signature on {module.name}")
    signature = body[-12 - size : -12]
    # Linux rejects authenticated attributes even when OpenSSL verifies them.
    cms = run("openssl", "cms", "-cmsout", "-print", "-inform", "DER", data=signature)
    fields = [line.strip() for line in cms.splitlines()]
    if (
        fields.count(b"signedAttrs:") != 1
        or fields[fields.index(b"signedAttrs:") + 1] != b"<ABSENT>"
        or b"eContent: <ABSENT>" not in fields
    ):
        sys.exit(f"Expected detached CMS without signed attributes on {module.name}")
    content = work / "content"
    content.write_bytes(body[: -12 - size])
    # Pin the signer directly. Ignore certificates carried inside the CMS.
    run(
        "openssl",
        "cms",
        "-verify",
        "-binary",
        "-inform",
        "DER",
        "-nointern",
        "-certfile",
        cert,
        "-noverify",
        "-content",
        content,
        "-out",
        "/dev/null",
        data=signature,
    )


def verify(image: Path, cert: Path, work: Path) -> None:
    der = run("openssl", "x509", "-in", cert, "-outform", "DER")
    if not der or der not in run("tar", "-xOf", image, "kernel"):
        sys.exit("Production certificate missing from kernel")
    # Use only the single certificate whose DER bytes we found in the image.
    signer = work / "signer.pem"
    signer.write_bytes(run("openssl", "x509", "-inform", "DER", data=der))
    initrd = run("tar", "-xOf", image, "initrd")
    run(
        "cpio",
        "-id",
        "--no-absolute-filenames",
        "packs/*",
        "SHA256SUMS",
        data=gzip.decompress(initrd),
        cwd=work,
    )
    run("sha256sum", "--strict", "-c", "SHA256SUMS", cwd=work)
    packs = sorted((work / "packs").glob("*.cpio.gz"))
    # The image's name, such as next-hyperv-amd64, ends with its architecture.
    extra = {"arm64": "gpu", "amd64": "kvm"}[image.stem.rsplit("-", 1)[-1]]
    expected = sorted(f"packs/{name}.cpio.gz" for name in ("docker", extra))
    manifest = (work / "SHA256SUMS").read_text().splitlines()
    if (
        sorted(line.split()[1] for line in manifest) != expected
        or [str(pack.relative_to(work)) for pack in packs] != expected
    ):
        sys.exit("Unexpected module pack set")
    for pack in packs:
        tree = work / pack.stem
        tree.mkdir()
        run(
            "cpio",
            "-id",
            "--no-absolute-filenames",
            data=gzip.decompress(pack.read_bytes()),
            cwd=tree,
        )
        modules = list(tree.rglob("*.ko*"))
        if not modules:
            sys.exit(f"No modules in {pack.name}")
        for module in modules:
            verify_module(module, signer, work)


if __name__ == "__main__":
    try:
        with TemporaryDirectory() as directory:
            verify(Path(sys.argv[1]), Path(sys.argv[2]), Path(directory))
    except (OSError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
