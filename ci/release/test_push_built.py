# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Push a two-platform layout with push-built.sh to a local registry.

The registry imitates what broke publishing to ghcr.io: the first read by digest
of a manifest that it has just accepted answers "not found".
"""

import hashlib
import json
import os
import re
import shutil
import subprocess
import threading
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import override
lazy from collections.abc import Iterator
lazy from pathlib import Path

import pytest

INDEX_TYPE = "application/vnd.oci.image.index.v1+json"
MANIFEST_TYPE = "application/vnd.oci.image.manifest.v1+json"
PATH = re.compile(r"^/v2/(?:afakt)/(blobs|manifests)/(.*?)(?:\?digest=(.*))?$")
BEFORE = b'{"schemaVersion": 2}'


def digest_of(body: bytes) -> str:
    """Name content as a registry does."""
    return "sha256:" + hashlib.sha256(body).hexdigest()


class Registry(ThreadingHTTPServer):
    """One repository, held in memory, whose `latest` names an older image."""

    def __init__(self) -> None:
        super().__init__(("127.0.0.1", 0), Handler)
        self.blobs: dict[str, bytes] = {}
        self.manifests: dict[str, bytes] = {digest_of(BEFORE): BEFORE}
        self.tags: dict[str, str] = {"latest": digest_of(BEFORE)}
        self.unread: set[str] = set()
        self.refused: str | None = None


class Handler(BaseHTTPRequestHandler):
    """The part of the distribution API that a push uses."""

    server: Registry

    @override
    def log_message(self, format: str, *args: object) -> None:
        """Keep the test output to the script's own."""

    def reply(self, status: int, body: bytes = b"", **headers: str) -> None:
        """Send a whole response, without a body to a HEAD request."""
        self.send_response(status)
        for name, value in headers.items():
            self.send_header(name.replace("_", "-"), value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def refuse(self, status: int, code: str) -> None:
        """Answer with a registry error."""
        self.reply(status, json.dumps({"errors": [{"code": code}]}).encode())

    def do_HEAD(self) -> None:
        """Report whether a blob or manifest exists."""
        self.read()

    def do_GET(self) -> None:
        """Serve a manifest, though not at the first read by its digest."""
        self.read()

    def read(self) -> None:
        """Answer a HEAD or GET."""
        kind, reference, _ = PATH.match(self.path).groups()
        if kind == "blobs":
            found, headers = self.server.blobs.get(reference), {}
        else:
            digest = self.server.tags.get(reference, reference)
            if self.command == "GET" and digest in self.server.unread:
                self.server.unread.remove(digest)
                self.refuse(404, "MANIFEST_UNKNOWN")
                return
            found = self.server.manifests.get(digest)
            headers = {}
            if found is not None:
                kind_of = json.loads(found).get("mediaType", MANIFEST_TYPE)
                headers = {"Content_Type": kind_of, "Docker_Content_Digest": digest}
        if found is None:
            self.refuse(404, "NOT_FOUND")
        else:
            self.reply(200, found, **headers)

    def do_POST(self) -> None:
        """Open a blob upload."""
        self.reply(202, Location="/v2/afakt/blobs/upload")

    def do_PUT(self) -> None:
        """Store a blob, or a manifest whose contents are all here."""
        body = self.rfile.read(int(self.headers["Content-Length"]))
        kind, reference, uploaded = PATH.match(self.path).groups()
        digest = digest_of(body)
        if kind == "blobs":
            assert uploaded.replace("%3A", ":") == digest
            self.server.blobs[digest] = body
        elif reference == self.server.refused:
            self.server.refused = None
            self.refuse(403, "DENIED")
            return
        else:
            manifest = json.loads(body)
            named = [*manifest.get("layers", []), manifest.get("config")]
            assert all(blob["digest"] in self.server.blobs for blob in named if blob)
            for child in manifest.get("manifests", []):
                assert child["digest"] in self.server.manifests
            self.server.manifests[digest] = body
            self.server.unread.add(digest)
            if not reference.startswith("sha256:"):
                self.server.tags[reference] = digest
        self.reply(201, Docker_Content_Digest=digest)


@pytest.fixture
def registry() -> Iterator[Registry]:
    """Serve a fresh registry for one test."""
    with Registry() as server:
        thread = threading.Thread(target=server.serve_forever)
        thread.start()
        yield server
        server.shutdown()
        thread.join()


class Layout:
    """An OCI layout of an index with an image for each of two platforms."""

    def __init__(self, path: Path) -> None:
        self.path = path
        (path / "blobs" / "sha256").mkdir(parents=True)
        self.blobs: dict[str, bytes] = {}
        self.manifests: dict[str, bytes] = {}
        shared = self.blob(b"base layer")
        children = [
            self.manifest(
                MANIFEST_TYPE,
                config=self.blob(f"{arch} config".encode()),
                layers=[shared, self.blob(f"{arch} layer".encode())],
            )
            for arch in ("amd64", "arm64")
        ]
        self.children = [child["digest"] for child in children]
        index = self.manifest(INDEX_TYPE, manifests=children)
        self.digest = index["digest"]
        (path / "oci-layout").write_text('{"imageLayoutVersion": "1.0.0"}')
        (path / "index.json").write_text(
            json.dumps({"schemaVersion": 2, "manifests": [index]})
        )

    def write(self, body: bytes) -> dict[str, object]:
        """Add a file to the layout, and describe it."""
        digest = digest_of(body)
        (self.path / "blobs" / "sha256" / digest.removeprefix("sha256:")).write_bytes(
            body
        )
        return {"digest": digest, "size": len(body)}

    def blob(self, body: bytes) -> dict[str, object]:
        """Add a config or layer."""
        self.blobs[digest_of(body)] = body
        return self.write(body)

    def manifest(self, media_type: str, **fields: object) -> dict[str, object]:
        """Add a manifest or index."""
        body = json.dumps(
            {"schemaVersion": 2, "mediaType": media_type, **fields}
        ).encode()
        self.manifests[digest_of(body)] = body
        return {"mediaType": media_type, **self.write(body)}


@pytest.fixture
def layout(tmp_path: Path) -> Layout:
    """Build the layout that the publish job takes over."""
    return Layout(tmp_path / "layout")


@pytest.fixture
def home(tmp_path: Path) -> Path:
    """Give one test a home with the pinned oras and no stored credentials."""
    # Copied once: an oras that has just run can still be busy to overwrite.
    (tmp_path / "bin").mkdir()
    shutil.copyfile("ci/release/third_party_tools/oras", tmp_path / "bin" / "oras")
    (tmp_path / "bin" / "oras").chmod(0o755)
    return tmp_path


def push(
    registry: Registry, layout: Layout, home: Path
) -> subprocess.CompletedProcess[str]:
    """Run push-built.sh as the publish job does."""
    return subprocess.run(
        [
            "/usr/bin/env",
            "bash",
            "ci/release/push-built.sh",
            str(layout.path),
            layout.digest,
            f"localhost:{registry.server_port}/afakt:v1",
        ],
        env={"HOME": str(home), "PATH": f"{home / 'bin'}:{os.environ['PATH']}"},
        capture_output=True,
        text=True,
        check=False,
    )


def assert_published(registry: Registry, layout: Layout) -> None:
    """The registry holds exactly the layout's image, under the version tag."""
    before = {digest_of(BEFORE): BEFORE}
    assert registry.manifests == before | layout.manifests
    assert registry.blobs == layout.blobs
    assert registry.tags == {"latest": digest_of(BEFORE), "v1": layout.digest}


def test_registry_hides_a_new_manifest_once(registry: Registry) -> None:
    """The imitation of ghcr.io answers 404 to the first read only."""
    connection = HTTPConnection("127.0.0.1", registry.server_port)
    statuses = []
    for method, path, body in [
        ("PUT", "v0", BEFORE),
        ("GET", digest_of(BEFORE), None),
        ("GET", digest_of(BEFORE), None),
    ]:
        connection.request(method, f"/v2/afakt/manifests/{path}", body)
        response = connection.getresponse()
        response.read()
        statuses.append(response.status)
    connection.close()
    assert statuses == [201, 404, 200]


def test_pushes_exactly_the_index(
    registry: Registry, layout: Layout, home: Path
) -> None:
    """Both platforms arrive, and a second run has nothing left to do."""
    for _ in range(2):
        result = push(registry, layout, home)
        assert result.returncode == 0, result.stderr
        assert_published(registry, layout)


@pytest.mark.parametrize("refused", ["second platform", "version tag"])
def test_next_run_finishes_a_failed_push(
    registry: Registry, layout: Layout, home: Path, refused: str
) -> None:
    """A failed push moves no tag, and running it again completes it."""
    registry.refused = {"second platform": layout.children[1], "version tag": "v1"}[
        refused
    ]
    result = push(registry, layout, home)
    assert result.returncode != 0
    assert registry.tags == {"latest": digest_of(BEFORE)}
    result = push(registry, layout, home)
    assert result.returncode == 0, result.stderr
    assert_published(registry, layout)


def test_refuses_a_name_that_is_no_digest(
    registry: Registry, layout: Layout, home: Path
) -> None:
    """A manifest cannot send the script to a file outside the layout."""
    child = {"mediaType": MANIFEST_TYPE, "digest": "sha256:../../secret", "size": 1}
    layout.digest = layout.manifest(INDEX_TYPE, manifests=[child])["digest"]
    result = push(registry, layout, home)
    assert result.returncode != 0
    assert "Not a digest" in result.stdout
    assert registry.blobs == {}
    assert registry.tags == {"latest": digest_of(BEFORE)}
