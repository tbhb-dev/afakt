#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Hand vm-base's pack modules to the signing runner and put the signed ones back.

extract TAR OUT          writes every module of every pack to OUT/PACK/PATH
attach TAR SIGNED OUT    writes TAR to OUT with each module replaced by SIGNED/PACK/PATH

attach takes a signed module only if it is the built module with one signature
appended, so the signer can't change a module's code. Every other entry of the pack
and initrd archives, cpio headers included, is copied as built.
"""

import gzip
import hashlib
import io
import sys
import tarfile
from pathlib import Path

MARKER = b"~Module signature appended~\n"
HEADER = b"\x00\x00\x02" + bytes(5)
Entry = tuple[bytes, bytes, bytes]  # newc header, name, data


def pad(offset: int) -> int:
    return -offset % 4


def entries(archive: bytes) -> list[Entry]:
    result, pos = [], 0
    while True:
        header = archive[pos : pos + 110]
        if header[:6] != b"070701":
            sys.exit("Expected a newc cpio archive")
        filesize, namesize = int(header[54:62], 16), int(header[94:102], 16)
        start = pos + 110 + namesize
        name = archive[pos + 110 : start - 1]
        start += pad(start)
        result.append((header, name, archive[start : start + filesize]))
        pos = start + filesize + pad(start + filesize)
        if name == b"TRAILER!!!":
            if archive[pos:].strip(b"\x00"):
                sys.exit("Data after the cpio trailer")
            return result


def archive(items: list[Entry]) -> bytes:
    out = bytearray()
    for header, name, data in items:
        size = f"{len(data):08X}".encode()
        if header[6:110] != header[6:110].upper():
            size = size.lower()
        out += header[:54] + size + header[62:] + name + b"\x00"
        out += bytes(pad(len(out))) + data
        out += bytes(pad(len(out)))
    # cpio pads its output to whole 512-byte blocks.
    return bytes(out + bytes(-len(out) % 512))


def path(name: bytes) -> str:
    result = name.decode().removeprefix("./")
    if result.startswith("/") or ".." in Path(result).parts:
        sys.exit(f"Unsafe archive path {result}")
    return result


def replace(items: list[Entry], index: int, data: bytes) -> None:
    header, name, _ = items[index]
    if int(header[38:46], 16) != 1:
        sys.exit(f"{path(name)} has several links")
    items[index] = (header, name, data)


def modules(pack: list[Entry]) -> list[tuple[int, str]]:
    found = [
        (i, path(name)) for i, (_, name, _) in enumerate(pack) if name.endswith(b".ko")
    ]
    if not found:
        sys.exit("A pack has no modules")
    return found


def initrd_packs(image: Path) -> tuple[list[Entry], dict[str, int]]:
    with tarfile.open(image) as tar:
        items = entries(gzip.decompress(tar.extractfile("initrd").read()))
    packs = {}
    for index, (_, name, _) in enumerate(items):
        if path(name).startswith("packs/") and name.endswith(b".cpio.gz"):
            packs[Path(path(name)).name.removesuffix(".cpio.gz")] = index
    if not packs:
        sys.exit("No module packs in the initrd")
    return items, packs


def extract(image: Path, out: Path) -> None:
    items, packs = initrd_packs(image)
    for pack, index in packs.items():
        content = entries(gzip.decompress(items[index][2]))
        for i, name in modules(content):
            if content[i][2].endswith(MARKER):
                sys.exit(f"{pack}/{name} is already signed")
            target = out / pack / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(content[i][2])


def signature_only(unsigned: bytes, signed: bytes) -> bool:
    if not signed.startswith(unsigned) or not signed.endswith(MARKER):
        return False
    tail = signed[len(unsigned) : -len(MARKER)]
    size = int.from_bytes(tail[-4:], "big")
    return size > 0 and len(tail) == size + 12 and tail[-12:-4] == HEADER


def sums(listing: bytes, digests: dict[str, str]) -> bytes:
    lines = []
    for line in listing.decode().splitlines():
        digest, name = line.split("  ", 1)
        lines.append(f"{digests.pop(name, digest)}  {name}\n")
    if digests:
        sys.exit(f"SHA256SUMS doesn't list {', '.join(sorted(digests))}")
    return "".join(lines).encode()


def attach(image: Path, signed: Path, out: Path) -> None:
    items, packs = initrd_packs(image)
    expected, digests = set(), {}
    for pack, index in packs.items():
        content = entries(gzip.decompress(items[index][2]))
        for i, name in modules(content):
            expected.add(f"{pack}/{name}")
            candidate = signed / pack / name
            if candidate.is_symlink() or not candidate.is_file():
                sys.exit(f"No signed module for {pack}/{name}")
            body = candidate.read_bytes()
            if not signature_only(content[i][2], body):
                sys.exit(
                    f"Signed {pack}/{name} isn't the built module plus one signature"
                )
            replace(content, i, body)
        data = gzip.compress(archive(content), compresslevel=9, mtime=0)
        replace(items, index, data)
        digests[path(items[index][1])] = hashlib.sha256(data).hexdigest()
    extra = {
        str(p.relative_to(signed)) for p in signed.rglob("*") if not p.is_dir()
    } - expected
    if extra:
        sys.exit(f"Unexpected signed files: {', '.join(sorted(extra))}")
    listing = next(
        i for i, (_, name, _) in enumerate(items) if path(name) == "SHA256SUMS"
    )
    replace(items, listing, sums(items[listing][2], digests))
    initrd = gzip.compress(archive(items), compresslevel=1, mtime=0)
    with (
        tarfile.open(image) as tar,
        tarfile.open(out, "w", format=tarfile.GNU_FORMAT) as target,
    ):
        if "SHA256SUMS" not in tar.getnames():
            sys.exit("No SHA256SUMS in the image")
        for member in tar.getmembers():
            data = tar.extractfile(member).read()
            if member.name == "initrd":
                data = initrd
            elif member.name == "SHA256SUMS":
                data = sums(data, {"initrd": hashlib.sha256(initrd).hexdigest()})
            member.size = len(data)
            target.addfile(member, io.BytesIO(data))


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["extract", image, out]:
            extract(Path(image), Path(out))
        case ["attach", image, signed, out]:
            attach(Path(image), Path(signed), Path(out))
        case _:
            sys.exit(__doc__)
