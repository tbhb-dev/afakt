#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu
jq="$PWD/$2"
cd "$1"
blob() {
  "$jq" -er "$2 | .digest | sub(\"sha256:\"; \"blobs/sha256/\")" "$1"
}
index=$(blob index.json '.manifests[0]')
"$jq" -e '[.manifests[].platform | .os + "/" + .architecture] | sort == ["linux/amd64","linux/arm64"]' "$index"
for i in 0 1; do
  manifest=$(blob "$index" ".manifests[$i]")
  config=$(blob "$manifest" '.config')
  "$jq" -e '.config | .User == "65532:65532" and .Entrypoint == ["/afakt-server"] and
        (.Volumes | has("/var/lib/afakt")) and
        (.Env | index("STATE_DIRECTORY=/var/lib/afakt/state") != null) and
        (.Labels | .["org.opencontainers.image.source"] == "https://github.com/tbhb-dev/afakt" and
        (.["org.opencontainers.image.revision"] | test("^[a-f0-9]{40}$")) and
        (.["org.opencontainers.image.version"] | length > 0 and . != "dev"))' "$config"
done
