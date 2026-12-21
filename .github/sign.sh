#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

binary=afakt
if [[ $1 == *.exe ]]; then
  binary=afakt.exe
fi
source_binary=$1
# Windows can provide only a manifest instead of a runfiles tree.
if [[ ${RUNFILES_MANIFEST_ONLY:-} == 1 ]]; then
  source_binary=$(awk -v key="$TEST_WORKSPACE/$1" '$1 == key {print substr($0, length(key) + 2)}' "$RUNFILES_MANIFEST_FILE")
fi
cp "$source_binary" "$TEST_UNDECLARED_OUTPUTS_DIR/$binary"
cd "$TEST_UNDECLARED_OUTPUTS_DIR"
chmod 755 "$binary"

os=$(uname)
if [[ $os == Darwin ]]; then
  entitlements="$TEST_TMPDIR/entitlements.plist"
  plutil -create xml1 "$entitlements"
  plutil -insert com\\.apple\\.security\\.virtualization -bool YES "$entitlements"
  identity=-
  if [[ -n ${APPLE_CERTIFICATE:-} && -n ${APPLE_CERTIFICATE_PASSWORD:-} &&
    -n ${APPLE_ID:-} && -n ${APPLE_PASSWORD:-} && -n ${APPLE_TEAM_ID:-} ]]; then
    keychain="$TEST_TMPDIR/build.keychain-db"
    password=$(openssl rand -hex 32)
    security create-keychain -p "$password" "$keychain"
    trap 'security delete-keychain "$keychain"' EXIT
    security unlock-keychain -p "$password" "$keychain"
    printf %s "$APPLE_CERTIFICATE" | base64 -D >"$TEST_TMPDIR/cert.p12"
    security import "$TEST_TMPDIR/cert.p12" -k "$keychain" -P "$APPLE_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
    security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
    identity=$(security find-identity -v -p codesigning "$keychain" | awk '/Developer ID Application:/ {print $2}')
    codesign --keychain "$keychain" --timestamp --force --options runtime --entitlements "$entitlements" --sign "${identity:?missing Developer ID}" "$binary"
  else
    echo "Unsigned macOS build (ad hoc)"
    codesign --force --options runtime --entitlements "$entitlements" --sign - "$binary"
    mv "$binary" afakt-unsigned
    binary=afakt-unsigned
  fi
  codesign --verify --strict --verbose "$binary"
  enabled=$(codesign -d --entitlements - --xml "$binary" | plutil -extract com\\.apple\\.security\\.virtualization raw -)
  [[ $enabled == true ]]
  codesign -dvv "$binary" 2>"$TEST_TMPDIR/details"
  grep -E 'flags=.*[,(]runtime[,)]' "$TEST_TMPDIR/details"
  if [[ $identity != - ]]; then
    ditto -c -k --keepParent "$binary" "$TEST_TMPDIR/afakt.zip"
    xcrun notarytool submit "$TEST_TMPDIR/afakt.zip" --apple-id "$APPLE_ID" --password "$APPLE_PASSWORD" \
      --team-id "$APPLE_TEAM_ID" --wait --output-format json >"$TEST_TMPDIR/result.json"
    status=$(plutil -extract status raw "$TEST_TMPDIR/result.json")
    [[ $status == Accepted ]]
    spctl --assess --type execute --verbose "$binary"
  fi
  shasum -a 256 "$binary" >SHA256SUMS
else
  sha256sum "$binary" >SHA256SUMS
fi
# A read-only fork token cannot mint an OIDC token. Never publish unsigned outputs.
if [[ ${FORK_PR:-} == true && -z ${ACTIONS_ID_TOKEN_REQUEST_TOKEN:-} ]]; then
  echo "Unsigned fork build, skipping publication"
  exit 0
fi
verified="$RUNNER_TEMP/verified"
for file in "$binary" SHA256SUMS; do
  if [[ -d $verified ]]; then
    # A watchdog retry can follow a completed signing test. Verify its
    # signatures against the freshly built files before accepting them.
    cmp "$file" "$verified/$file"
    cp "$verified/$file.sigstore.json" "$file.sigstore.json"
  else
    cosign sign-blob --yes --bundle "$file.sigstore.json" "$file"
  fi
  cosign verify-blob --bundle "$file.sigstore.json" \
    --certificate-identity "https://github.com/$GITHUB_WORKFLOW_REF" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com "$file"
done

# Publish the complete set at once so an interrupted copy cannot be reused.
if [[ ! -d $verified ]]; then
  pending=$(mktemp -d "$RUNNER_TEMP/verified.XXXXXX")
  if ! cp "$binary" SHA256SUMS ./*.sigstore.json "$pending/"; then
    rm -rf "$pending"
    exit 1
  fi
  mv "$pending" "$verified"
fi
