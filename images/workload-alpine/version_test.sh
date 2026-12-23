#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Ask each agent for its version as the run user, and check that the image names
# no source repository: version_test.sh JQ IMAGE ARCH.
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

docker run --rm --network none --user 1000:1000 --platform "linux/$arch" "$tag" \
  bash -c 'set -e; id -un; claude --version; codex --version' >"$TEST_TMPDIR/versions"
cat "$TEST_TMPDIR/versions"
grep -qx agent "$TEST_TMPDIR/versions"
grep -qxE '[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)' "$TEST_TMPDIR/versions"
grep -qxE 'codex-cli [0-9]+\.[0-9]+\.[0-9]+' "$TEST_TMPDIR/versions"
