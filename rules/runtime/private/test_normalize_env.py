# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# cspell:words codesign libpython sysconfigdata

import base64
import hashlib
import os
import subprocess
from typing import TYPE_CHECKING

import pytest
lazy from pytest_mock import MockerFixture

from runtime.private import normalize_env

if TYPE_CHECKING:
    from pathlib import Path


def test_generated_inputs_match_across_repository_paths(tmp_path: Path) -> None:
    roots = [tmp_path / "first", tmp_path / "second output base's root"]
    outputs = []
    for root in roots:
        install = root / "python/cpython"
        stdlib = install / "lib/python3.15"
        stdlib.mkdir(parents=True)
        sysconfig = stdlib / "_sysconfigdata__example.py"
        sysconfig.write_bytes(
            b"build_time_vars = {'prefix': '" + os.fsencode(install) + b"'}\n"
        )
        scripts = root / "venv/bin"
        scripts.mkdir(parents=True)
        interpreter = os.fsencode(scripts) + b"/python"
        plain = scripts / "plain"
        plain.write_bytes(b"#!" + interpreter + b"3.15\nprint('plain')\n")
        wrapped = scripts / "wrapped"
        header = b"#!" + interpreter
        if b" " in interpreter:
            quoted = interpreter.replace(b"'", b"""'"'"'""")
            header = b"#!/bin/sh\n'''exec' '" + quoted + b"' \"$0\" \"$@\"\n' '''"
        wrapped.write_bytes(header + b"\nprint('wrapped')\n")
        native = scripts / "native"
        native.write_bytes(b"\x7fELF\x00\xff")
        site_packages = root / "venv/lib/python3.15/site-packages"
        record = site_packages / "example.dist-info/RECORD"
        record.parent.mkdir(parents=True)
        original = wrapped.read_bytes()
        record.write_text(
            f"../../../bin/wrapped,sha256={hashlib.sha256(original).hexdigest()},{len(original)}\n"
            "example.dist-info/RECORD,,\n",
            encoding="utf-8",
        )
        (scripts / "activate").write_bytes(os.fsencode(root))
        (scripts / "directory").mkdir()
        pycache = stdlib / "__pycache__"
        pycache.mkdir()
        (pycache / "cached.pyc").write_bytes(os.fsencode(root))
        untouched = site_packages / "unrelated.dist-info/RECORD"
        untouched.parent.mkdir()
        untouched.write_bytes(b'"unrelated.dist-info/RECORD",,\r\n')

        normalize_env.normalize(root, install, site_packages)
        files = (plain, wrapped, native, sysconfig, record, untouched)
        outputs.append([path.read_bytes() for path in files])

    assert outputs[0] == outputs[1]
    assert all(os.fsencode(root) not in data for root in roots for data in outputs[0])
    assert outputs[0][:4] == [
        b"#!/usr/bin/env python3.15\nprint('plain')\n",
        b"#!/usr/bin/env python\nprint('wrapped')\n",
        b"\x7fELF\x00\xff",
        b"build_time_vars = {'prefix': '/install'}\n",
    ]
    data = outputs[0][1]
    digest = base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=")
    assert outputs[0][4] == (
        b"../../../bin/wrapped,sha256="
        + digest
        + f",{len(data)}\n".encode()
        + b"example.dist-info/RECORD,,\n"
    )
    assert outputs[0][5] == b'"unrelated.dist-info/RECORD",,\r\n'


@pytest.mark.parametrize("name", ["venv/bin/native", "python/cpython/lib/extension.so"])
def test_rejects_paths_in_binary_inputs(tmp_path: Path, name: str) -> None:
    (tmp_path / "venv/bin").mkdir(parents=True)
    path = tmp_path / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(b"\xff\x00" + os.fsencode(tmp_path))
    with pytest.raises(
        ValueError, match=f"^{name} contains the absolute repository path$"
    ):
        normalize_env.normalize(
            tmp_path, tmp_path / "python/cpython", tmp_path / "site-packages"
        )


def test_normalizes_only_the_patched_dylib(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    (tmp_path / "venv/bin").mkdir(parents=True)
    install = tmp_path / "python/cpython"
    lib = install / "lib"
    lib.mkdir(parents=True)
    patched = lib / "libpython3.15.dylib"
    patched.write_bytes(b"\xff\x00" + os.fsencode(patched))
    clean = lib / "libpython3.dylib"
    clean.write_bytes(b"\xff\x00")

    def run(*_args: object, **_kwargs: object) -> None:
        patched.write_bytes(b"\xff\x00@rpath/libpython3.15.dylib")

    runner = mocker.patch.object(subprocess, "run", autospec=True, side_effect=run)

    normalize_env.normalize(tmp_path, install, tmp_path / "site-packages")

    assert runner.call_args_list == [
        mocker.call(
            [
                "/usr/bin/install_name_tool",
                "-id",
                "@rpath/libpython3.15.dylib",
                patched,
            ],
            check=True,
        ),
        mocker.call(
            [
                "/usr/bin/codesign",
                "--force",
                "--sign",
                "-",
                "--timestamp=none",
                patched,
            ],
            check=True,
        ),
    ]


def test_binary_with_a_python_shebang_is_untouched(tmp_path: Path) -> None:
    binary = tmp_path / "binary"
    data = b"#!" + os.fsencode(tmp_path) + b"/python\n\x00"
    binary.write_bytes(data)
    assert normalize_env.normalize_scripts(tmp_path) == {}
    assert binary.read_bytes() == data


def test_a_skipped_entry_does_not_end_the_scan(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    # A folder lists its entries in any order, so the test sets the order.
    names = ("folder", "binary", "script")
    folder, binary, script = entries = [tmp_path / name for name in names]
    folder.mkdir()
    binary.write_bytes(b"\x00")
    script.write_bytes(b"#!" + os.fsencode(tmp_path) + b"/python\n")
    mocker.patch.object(type(tmp_path), "iterdir", return_value=entries)
    assert list(normalize_env.normalize_scripts(tmp_path)) == ["../../../bin/script"]
    assert script.read_bytes() == b"#!/usr/bin/env python\n"


def test_checks_files_under_linked_directories(tmp_path: Path) -> None:
    install = tmp_path / "install"
    install.mkdir()
    lib = tmp_path / "lib"
    lib.mkdir()
    (lib / "extension.so").write_bytes(os.fsencode(tmp_path))
    (install / "linked").symlink_to(lib, target_is_directory=True)
    with pytest.raises(ValueError, match=r"^install/linked/extension\.so contains"):
        normalize_env.check_paths(tmp_path, tmp_path, install)


def test_record_preserves_embedded_line_endings(tmp_path: Path) -> None:
    record = tmp_path / "example.dist-info/RECORD"
    record.parent.mkdir()
    record.write_bytes(b'"a\r\nb",,\nlauncher,,\n')
    normalize_env.update_records(tmp_path, {"launcher": ("sha256=abc", "3")})
    assert record.read_text(encoding="utf-8", newline="") == (
        '"a\r\nb",,\nlauncher,sha256=abc,3\n'
    )


def test_record_uses_explicit_utf8(tmp_path: Path, mocker: MockerFixture) -> None:
    # A default encoding can mask a missing argument on UTF-8 hosts.
    record = tmp_path / "example.dist-info/RECORD"
    record.parent.mkdir()
    record.write_bytes(b"launcher,,\n")
    opened = mocker.spy(type(record), "open")
    written = mocker.spy(type(record), "write_text")

    normalize_env.update_records(tmp_path, {"launcher": ("sha256=abc", "3")})

    assert opened.call_args_list[0].kwargs["encoding"].lower() == "utf-8"
    assert written.call_args_list[0].kwargs["encoding"].lower() == "utf-8"


def test_record_updates_all_matching_rows_in_order(tmp_path: Path) -> None:
    record = tmp_path / "example.dist-info/RECORD"
    record.parent.mkdir()
    record.write_bytes(b"first,old,1\nother,keep,2\nlast,,\n")

    normalize_env.update_records(
        tmp_path, {"last": ("sha256=xyz", "4"), "first": ("sha256=abc", "3")}
    )

    assert (
        record.read_bytes() == b"first,sha256=abc,3\nother,keep,2\nlast,sha256=xyz,4\n"
    )


def test_unmatched_record_is_never_written(
    tmp_path: Path, mocker: MockerFixture
) -> None:
    record = tmp_path / "example.dist-info/RECORD"
    record.parent.mkdir()
    record.write_bytes(b"other,keep,2\n")
    written = mocker.spy(type(record), "write_text")

    normalize_env.update_records(tmp_path, {"launcher": ("sha256=abc", "3")})

    written.assert_not_called()
