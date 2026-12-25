#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Ask each agent for its version as the run user. Check the home folder, the
# settings for each agent's first start, that Codex's background server starts
# and doesn't update itself, and that the image names no source repository:
# version_test.sh JQ IMAGE ARCH.
set -euo pipefail
jq=$1 image=$2 arch=${3%_v8}

blobs=$image/blobs/sha256
digest=$("$jq" -er '.manifests[0].digest' "$image/index.json")
config=$("$jq" -er '.config.digest' "$blobs/${digest#sha256:}")
"$jq" -e '.config.Labels["org.opencontainers.image.source"] == null' "$blobs/${config#sha256:}" >/dev/null
tag=version-test:$BASHPID
# shellcheck disable=SC2016 # jq expands $tag.
"$jq" --arg tag "$tag" '
  def blob: "blobs/sha256/" + (.digest | split(":")[1]);
  [{Config: (.config | blob), RepoTags: [$tag], Layers: [.layers[] | blob]}]
' "$blobs/${digest#sha256:}" >"$TEST_TMPDIR/manifest.json"
tar -chf "$TEST_TMPDIR/image.tar" -C "$image" blobs -C "$TEST_TMPDIR" manifest.json
docker load -i "$TEST_TMPDIR/image.tar"
trap 'docker image rm "$tag" >/dev/null' EXIT

run() { docker run --rm --network none --user 1000:1000 --platform "linux/$arch" "$tag" "$@"; }

run cat /home/agent/.claude.json >"$TEST_TMPDIR/claude.json"
"$jq" -e '.hasCompletedOnboarding and .projects["/workspace"].hasTrustDialogAccepted' "$TEST_TMPDIR/claude.json"
run cat /etc/codex/config.toml >"$TEST_TMPDIR/codex.toml"
grep -A1 -Fx '[projects."/workspace"]' "$TEST_TMPDIR/codex.toml" | grep -Fx 'trust_level = "trusted"'
run cat /home/agent/.codex/auth.json >"$TEST_TMPDIR/codex-auth.json"
"$jq" -e '.auth_mode == "chatgpt" and .tokens.access_token == "placeholder" and .tokens.refresh_token == "placeholder" and .last_refresh == "2099-01-01T00:00:00Z"' "$TEST_TMPDIR/codex-auth.json"
run bash -c 'set -e; pwd; cd; stat -c "%n %u:%g %a" "$PWD" .claude.json .codex .codex/auth.json; touch new .codex/new' >"$TEST_TMPDIR/home"
diff - "$TEST_TMPDIR/home" <<'EOF'
/workspace
/home/agent 1000:1000 755
.claude.json 1000:1000 600
.codex 1000:1000 700
.codex/auth.json 1000:1000 600
EOF

run bash -c 'set -e; id -un; claude --version; codex --version; codex login status 2>&1' >"$TEST_TMPDIR/versions"
cat "$TEST_TMPDIR/versions"
grep -qx agent "$TEST_TMPDIR/versions"
grep -qxE '[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)' "$TEST_TMPDIR/versions"
grep -qxE 'codex-cli [0-9]+\.[0-9]+\.[0-9]+' "$TEST_TMPDIR/versions"
grep -qx 'Logged in using ChatGPT' "$TEST_TMPDIR/versions"

# An interactive codex starts its background server from the image's package.
# The brackets keep pgrep from finding this shell.
run bash -c 'codex app-server daemon start && ! pgrep -f "daemon pid-update-loo[p]"'
