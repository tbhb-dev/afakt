#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

python3 - "$1" <<'PY'
import io
import os
from pathlib import Path
import re
import subprocess
import sys
import threading
import zipfile
from http.server import BaseHTTPRequestHandler, HTTPServer

workflow = Path(".github/workflows/ci.yml").read_text()
if workflow.count("--action_env=GOPROXY=") != 1:
    sys.exit("define the Go action environment once for the workflow")

# A warm repository cache can hide a missing tool fetch on CI.
steps = [
    "GO_ACTION_ENV: --action_env=GOPROXY=off",
    'bazel fetch --config=ci "$GO_ACTION_ENV" //...',
    'bazel build --config=ci "$GO_ACTION_ENV" --repo_env=GOPROXY=off //...',
    "bazel-opts: --config=ci ${{ env.GO_ACTION_ENV }}",
    'bazel test --config=ci "$GO_ACTION_ENV" --test_summary=short',
]
if workflow.count(steps[-1]) != 2:
    sys.exit("use the shared Go action environment for affected and full tests")
positions = [workflow.index(step) for step in steps]
if positions != sorted(positions):
    sys.exit("fetch Go tools before the offline build")

# Renovate regenerates vendor/, and CI checks what it wrote.
for step in (
    "bash third_party/vendor.sh",
    "git diff --cached --exit-code --stat -- vendor",
    'bazel run --config=ci "$GO_ACTION_ENV" //:gazelle_go',
    'bazel run --config=ci "$GO_ACTION_ENV" //:gazelle.check',
):
    if step not in workflow:
        sys.exit(f"CI must run {step}")

prefix = "common --repo_env=GOPROXY="
[policy] = [line[len(prefix):] for line in Path(".bazelrc").read_text().splitlines()
            if line.startswith(prefix)]

# Each workspace that downloads Go modules has the setting, and so does each command
# of a workflow or a script that downloads them without Bazel.
command = re.compile(
    r"^(?!\s*#)(.*?)\bgo (?:-C \S+ )?(?:get|install|run|mod (?:download|tidy|vendor))\b", re.M
)
workspaces = commands = 0
for folder, _, names in os.walk("."):
    for path in (Path(folder, name) for name in names):
        if path.name == "MODULE.bazel" and '"go_deps"' in path.read_text():
            workspaces += 1
            if f"\n{prefix}{policy}\n" not in path.with_name(".bazelrc").read_text():
                sys.exit(f"{path.with_name('.bazelrc')} needs the line {prefix}{policy}")
        if path.suffix == ".sh" or (".github" in path.parts and path.suffix == ".yml"):
            for before in command.findall(re.sub(r"\\\n\s*", "", path.read_text())):
                commands += 1
                if not before.endswith(f"GOPROXY='{policy}' "):
                    sys.exit(f"{path}: put GOPROXY='{policy}' in front of the go command")
if workspaces < 3 or commands < 3:
    sys.exit(f"found only {workspaces} workspaces and {commands} go commands")

module = "example.org/retry"
version = "v1.0.0"
mod = f"module {module}\n".encode()
archive = io.BytesIO()
with zipfile.ZipFile(archive, "w") as z:
    z.writestr(f"{module}@{version}/go.mod", mod)
files = {
    "info": b'{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}',
    "mod": mod,
    "zip": archive.getvalue(),
}


class Proxy(BaseHTTPRequestHandler):
    def do_GET(self):
        name = self.path.rsplit(".", 1)[-1]
        if self.path != f"/{module}/@v/{version}.{name}" or name not in files:
            self.send_error(404)
            return
        if name == self.server.failure:
            self.server.attempts += 1
            if self.server.attempts == 1:
                self.send_error(503)
                return
        self.send_response(200)
        self.end_headers()
        self.wfile.write(files[name])


for failure in ("info", "zip"):
    with HTTPServer(("127.0.0.1", 0), Proxy) as server:
        server.failure = failure
        server.attempts = 0
        threading.Thread(target=server.serve_forever, daemon=True).start()
        local = f"http://127.0.0.1:{server.server_port}"
        env = dict(
            os.environ,
            GOPROXY=policy.replace("https://proxy.golang.org", local),
            GOSUMDB="off",
            GOPATH=os.path.join(os.environ["TEST_TMPDIR"], failure),
        )
        subprocess.run(
            [sys.argv[1], "mod", "download", f"{module}@{version}"],
            env=env, check=True, timeout=15,
        )
        server.shutdown()
        if server.attempts != 2:
            sys.exit(f"expected two {failure} requests, got {server.attempts}")
PY
