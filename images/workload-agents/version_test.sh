#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Ask each agent for its version as the run user. Check that the tools beside
# them start, the C library, the library that Node needs, the certificates, the
# home folder, the settings for each agent's first start, that Codex's
# background server starts and doesn't update itself, and that the image names
# no source repository. Also start each ACP endpoint and check its version:
# version_test.sh JQ IMAGE ARCH CODEX_AUTH_TEST AGY_TOKEN_TEST.
set -euo pipefail
jq=$1 image=$2 arch=${3%_v8} codex_auth_test=$4 agy_token_test=$5

blobs=$image/blobs/sha256
digest=$("$jq" -er '.manifests[0].digest' "$image/index.json")
config=$("$jq" -er '.config.digest' "$blobs/${digest#sha256:}")
"$jq" -e '.config.Labels["org.opencontainers.image.source"] == null and
  (.config.Labels["org.opencontainers.image.revision"] | test("^[a-f0-9]{40}$"))' "$blobs/${config#sha256:}" >/dev/null
tag=version-test:$BASHPID
# shellcheck disable=SC2016 # jq expands $tag.
"$jq" --arg tag "$tag" '
  def blob: "blobs/sha256/" + (.digest | split(":")[1]);
  [{Config: (.config | blob), RepoTags: [$tag], Layers: [.layers[] | blob]}]
' "$blobs/${digest#sha256:}" >"$TEST_TMPDIR/manifest.json"

# Some unpackers give implicit parent directories default ownership and mode.
layers=$("$jq" -er '.[0].Layers[]' "$TEST_TMPDIR/manifest.json")
for layer in $layers; do
  tar -tf "$image/$layer" | awk -v layer="$layer" '
    { sub(/^(\.\/)+/, ""); sub(/\/$/, "") }
    $0 == "home/ubuntu" { home = 1 }
    /^home\/ubuntu\// { child = 1 }
    END {
      if (child && !home) {
        print layer ": missing home/ubuntu directory entry" > "/dev/stderr"
        exit 1
      }
    }
  '
done

tar -chf "$TEST_TMPDIR/image.tar" -C "$image" blobs -C "$TEST_TMPDIR" manifest.json
docker load -i "$TEST_TMPDIR/image.tar"
trap 'docker image rm "$tag" >/dev/null' EXIT

run() { docker run --rm -i --network none --user 1000:1000 --platform "linux/$arch" "$tag" "$@"; }

run cat /home/ubuntu/.claude.json >"$TEST_TMPDIR/claude.json"
"$jq" -e '.hasCompletedOnboarding and .projects["/workspace"].hasTrustDialogAccepted' "$TEST_TMPDIR/claude.json"
run cat /etc/codex/config.toml >"$TEST_TMPDIR/codex.toml"
grep -A1 -Fx '[projects."/workspace"]' "$TEST_TMPDIR/codex.toml" | grep -Fx 'trust_level = "trusted"'
run cat /home/ubuntu/.codex/auth.json >"$TEST_TMPDIR/codex-auth.json"
bash "$codex_auth_test" "$jq" "$TEST_TMPDIR/codex-auth.json"
run cat /home/ubuntu/.gemini/antigravity-cli/antigravity-oauth-token >"$TEST_TMPDIR/agy-token"
bash "$agy_token_test" "$jq" "$TEST_TMPDIR/agy-token"
run bash -c '
  set -e
  pwd
  cd
  stat -c "%n %u:%g %a" "$PWD" .claude.json .codex .codex/auth.json \
    .gemini .gemini/antigravity-cli .gemini/antigravity-cli/cache \
    .gemini/antigravity-cli/antigravity-oauth-token \
    .gemini/antigravity-cli/cache/onboarding.json \
    .gemini/antigravity-cli/settings.json
  touch new .codex/new .gemini/antigravity-cli/new .gemini/antigravity-cli/cache/new
' >"$TEST_TMPDIR/home"
diff - "$TEST_TMPDIR/home" <<'EOF'
/workspace
/home/ubuntu 1000:1000 750
.claude.json 1000:1000 600
.codex 1000:1000 700
.codex/auth.json 1000:1000 600
.gemini 1000:1000 700
.gemini/antigravity-cli 1000:1000 700
.gemini/antigravity-cli/cache 1000:1000 700
.gemini/antigravity-cli/antigravity-oauth-token 1000:1000 600
.gemini/antigravity-cli/cache/onboarding.json 1000:1000 600
.gemini/antigravity-cli/settings.json 1000:1000 600
EOF

run bash -c '
  set -e
  id -un
  claude --version
  codex --version
  agy --version
  codex login status 2>&1
  git --version
  curl --version
  mise --version
  printf "af %s\n" "$(af version)"
  getconf GNU_LIBC_VERSION
  test -s /etc/ssl/certs/ca-certificates.crt
  # Node needs it, and mise installs Node only in a workload.
  python3 -c "import ctypes; ctypes.CDLL(\"libatomic.so.1\")"
' >"$TEST_TMPDIR/versions"
cat "$TEST_TMPDIR/versions"
grep -qx ubuntu "$TEST_TMPDIR/versions"
grep -qE '^git version [0-9]' "$TEST_TMPDIR/versions"
grep -qE '^curl [0-9]' "$TEST_TMPDIR/versions"
grep -qE '^2026\.12\.18 linux-' "$TEST_TMPDIR/versions"
grep -qE '^af .' "$TEST_TMPDIR/versions"
grep -qxE 'glibc [0-9]+\.[0-9]+' "$TEST_TMPDIR/versions"
grep -qxE '[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)' "$TEST_TMPDIR/versions"
grep -qxE 'codex-cli [0-9]+\.[0-9]+\.[0-9]+' "$TEST_TMPDIR/versions"
grep -qx '1.6.4' "$TEST_TMPDIR/versions"
grep -qx 'Logged in using ChatGPT' "$TEST_TMPDIR/versions"

# An interactive codex starts its background server from the image's package.
# The brackets keep pgrep from finding this shell.
run bash -c 'codex app-server daemon start && ! pgrep -f "daemon pid-update-loo[p]"'

# Requirement 01mba0kmq2eyz85hk5aqwd0jg5, initialize-over-stdio.
check_acp() {
  run timeout --kill-after=5s 30s python3 - "$@" <<'PY'
import json
import subprocess
import sys

version, *command = sys.argv[1:]
print(f"Initializing {' '.join(command)}", flush=True)
request = {
    "jsonrpc": "2.0",
    "id": 1,
    "method": "initialize",
    "params": {"protocolVersion": 1, "clientCapabilities": {}},
}
with subprocess.Popen(
    command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True
) as process:
    try:
        print(json.dumps(request), file=process.stdin, flush=True)
        for line in process.stdout:
            reply = json.loads(line)
            if reply.get("id") == request["id"]:
                break
        else:
            sys.exit(f"{command[0]} closed stdout before replying to initialize")

        result = reply.get("result", {})
        if (
            reply.get("jsonrpc") != "2.0"
            or "error" in reply
            or result.get("protocolVersion") != 1
            or result.get("agentInfo", {}).get("version") != version
        ):
            sys.exit(f"{command[0]} returned an unexpected initialize reply: {reply}")
    finally:
        process.kill()
PY
}

check_acp 0.120.1 claude-agent-acp
check_acp 2.18.0 codex-acp
check_acp 1.6.4 agy acp --stdio
