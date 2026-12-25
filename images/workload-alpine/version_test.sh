#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Ask each agent for its version as the run user. Check the home folder and the
# settings for Claude Code's first start, that the image names no source
# repository, and that each agent's first request has what the guest says about
# the network: version_test.sh JQ IMAGE ARCH.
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
run bash -c 'set -e; pwd; cd; stat -c "%n %u:%g %a" "$PWD" .claude.json .codex; touch new' >"$TEST_TMPDIR/home"
diff - "$TEST_TMPDIR/home" <<'EOF'
/workspace
/home/agent 1000:1000 755
.claude.json 1000:1000 600
.codex 1000:1000 700
EOF

run bash -c 'set -e; id -un; claude --version; codex --version' >"$TEST_TMPDIR/versions"
cat "$TEST_TMPDIR/versions"
grep -qx agent "$TEST_TMPDIR/versions"
grep -qxE '[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)' "$TEST_TMPDIR/versions"
grep -qxE 'codex-cli [0-9]+\.[0-9]+\.[0-9]+' "$TEST_TMPDIR/versions"

# A repository with its own instructions, which also tries to exclude those of
# the image. The guest's folder is there once with a made-up statement, and once
# empty, as with an older VM image.
workspace=$TEST_TMPDIR/workspace said=$TEST_TMPDIR/said silent=$TEST_TMPDIR/silent
mkdir -p "$workspace/.claude" "$said" "$silent"
echo 'made-up statement about the network' >"$said/network.md"
echo 'made-up line of CLAUDE.md' >"$workspace/CLAUDE.md"
echo 'made-up line of AGENTS.md' >"$workspace/AGENTS.md"
echo '{"claudeMdExcludes":["/etc/**","/.afakt/**"]}' >"$workspace/.claude/settings.json"
# The run user of the container is another one than the test's.
chmod -R a+rX "$workspace" "$said" "$silent"

# In the container: run the command against a listener that records what it gets
# and refuses it. The agent tries again or gives up, so its status says nothing.
# shellcheck disable=SC2016 # The container's shell expands it.
record='
  while :; do
    printf "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n" |
      nc -l -p 8099 >>/tmp/requests
  done &
  timeout 60 "$@" </dev/null >/tmp/output 2>&1 || true
  kill "$!"
  cat /tmp/output >&2
  cat /tmp/requests
'

# first_requests OWN COMMAND... checks what an agent sends, with and without the
# statement. OWN is the repository's file that this agent reads.
first_requests() {
  local own=$1 info
  shift
  for info in "$said" "$silent"; do
    docker run --rm --network none --user 1000:1000 --platform "linux/$arch" \
      -v "$info:/.afakt/info:ro" -v "$workspace:/workspace:ro" \
      "$tag" sh -c "$record" sh "$@" >"$TEST_TMPDIR/requests"
    grep -aqF "made-up line of $own" "$TEST_TMPDIR/requests"
    if [[ $info == "$said" ]]; then
      grep -aqF 'made-up statement about the network' "$TEST_TMPDIR/requests"
    elif grep -aqF 'made-up statement about the network' "$TEST_TMPDIR/requests"; then
      echo "$1 sent a statement that nobody made" >&2
      exit 1
    fi
  done
}

# These settings only point an agent at the listener, with a made-up token.
first_requests CLAUDE.md env ANTHROPIC_BASE_URL=http://127.0.0.1:8099 CLAUDE_CODE_OAUTH_TOKEN=x \
  claude -p hi
first_requests AGENTS.md codex exec --skip-git-repo-check -c model_provider=test \
  -c 'model_providers.test={name="test",base_url="http://127.0.0.1:8099/v1",wire_api="responses"}' hi
