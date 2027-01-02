#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Sign a release's macOS programs with the Developer ID, have Apple notarize
# them, and check them. A release fails when any of this does.
#
# Usage: macos-sign.sh release DIR
#          Signs, notarizes and checks the programs in DIR, as release.yml does.
#        macos-sign.sh sign DIR
#        macos-sign.sh check DIR
#          One step alone, so that a self-made certificate can try it.
#
# DIR holds NAME/NAME-darwin_arm64 for each program below.
set -euo pipefail

mode=${1:?release, sign or check}
dir=${2:?folder of the programs}
programs=(afakt afakt-server afakt-worker afakt-workload afaktup af-next afakt-next afakt-server-next afakt-worker-next afakt-workload-next afakt-workload-proxy-next afaktup-next)
# virtualizes NAME: whether the program starts virtual machines, and so has the
# entitlement for them.
virtualizes() { [[ $1 == afakt || $1 == afakt-workload || $1 == afakt-workload-next ]]; }
team=ZPN2QQK4JQ
# Apple's marks of a Developer ID certificate and of the authority above it.
developer_id='anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] exists and certificate leaf[field.1.2.840.113635.100.6.1.13] exists'
entitlements=$(dirname "$0")/../../images/vm-base/vz.plist
certificate=(APPLE_CERTIFICATE APPLE_CERTIFICATE_PASSWORD)
notary=(APPLE_NOTARY_KEY APPLE_NOTARY_KEY_ID APPLE_NOTARY_ISSUER_ID)

require() {
  local name missing=
  for name; do
    [[ -n ${!name:-} ]] || missing+=" $name"
  done
  if [[ -n $missing ]]; then
    echo "::error::missing from the macos-signing environment:$missing" >&2
    exit 1
  fi
}

# The keychain lasts only as long as this script. Deleting it also takes it out
# of the user's search list.
work=$(mktemp -d)
keychain=$work/release.keychain-db
cleanup() {
  if [[ -f $keychain ]]; then security delete-keychain "$keychain"; fi
  rm -rf "$work"
}
trap cleanup EXIT

# timestamped OPTION...: codesign with a timestamp. It tries again when Apple's
# timestamp server doesn't answer.
timestamped() {
  local wait said code
  for wait in 5 15 45 ''; do
    code=0
    said=$(codesign --timestamp "$@" 2>&1) || code=$?
    if [[ -n $said ]]; then printf '%s\n' "$said" >&2; fi
    case $code:$said in
    0:*) return 0 ;;
    *'A timestamp was expected but was not found'* | *'timestamp service is not available'*) ;;
    *) return "$code" ;;
    esac
    if [[ -n $wait ]]; then sleep "$wait"; fi
  done
  echo "::error::Apple's timestamp server didn't answer" >&2
  return "$code"
}

sign() {
  local line password identity name list search=() entitle
  list=$(security list-keychains -d user)
  while IFS= read -r line; do
    line=${line#*\"}
    if [[ -n $line ]]; then search+=("${line%\"}"); fi
  done <<<"$list"
  password=$(openssl rand -hex 32)
  security create-keychain -p "$password" "$keychain"
  security unlock-keychain -p "$password" "$keychain"
  printf %s "$APPLE_CERTIFICATE" | base64 -D >"$work/certificate.p12"
  security import "$work/certificate.p12" -k "$keychain" -P "$APPLE_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
  security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
  # codesign builds the certificate chain from the search list alone, even with
  # --keychain.
  security list-keychains -d user -s "$keychain" ${search[@]+"${search[@]}"}
  # No -v, which lists only the identities that this Mac trusts, and so never a
  # self-made one. check decides what a release accepts.
  identity=$(security find-identity -p codesigning "$keychain" |
    awk '/Developer ID Application:/ {id = $2} END {print id}')
  for name in "${programs[@]}"; do
    entitle=()
    if virtualizes "$name"; then entitle=(--entitlements "$entitlements"); fi
    timestamped --keychain "$keychain" --force --options runtime \
      --identifier "dev.tbhb.$name" ${entitle[@]+"${entitle[@]}"} \
      --sign "${identity:?no Developer ID Application identity}" "$dir/$name/$name-darwin_arm64"
  done
}

notarize() {
  local name id status='' key
  mkdir "$work/submit"
  for name in "${programs[@]}"; do
    cp "$dir/$name/$name-darwin_arm64" "$work/submit/"
  done
  # A bare program can't carry a stapled ticket. Gatekeeper asks Apple for it.
  ditto -c -k "$work/submit" "$work/programs.zip"
  (umask 077 && printf '%s\n' "$APPLE_NOTARY_KEY" >"$work/notary.p8")
  key=(--key "$work/notary.p8" --key-id "$APPLE_NOTARY_KEY_ID" --issuer "$APPLE_NOTARY_ISSUER_ID")
  if xcrun notarytool submit "$work/programs.zip" "${key[@]}" --wait --timeout 30m \
    --output-format json >"$work/result.json"; then
    status=$(plutil -extract status raw "$work/result.json")
  fi
  cat "$work/result.json"
  echo
  if [[ $status != Accepted ]]; then
    # The log says why Apple refused. A submission that timed out has none yet.
    if id=$(plutil -extract id raw "$work/result.json"); then
      xcrun notarytool log "$id" "${key[@]}" || true
    fi
    echo "::error::Apple didn't accept the programs (status: ${status:-none})" >&2
    exit 1
  fi
}

# check runs every check on every program, so one run names all that's wrong.
check() {
  local name file details entitled shown failed=0
  refuse() {
    echo "::error::$name: $1" >&2
    failed=1
  }
  for name in "${programs[@]}"; do
    file=$dir/$name/$name-darwin_arm64
    codesign --verify --strict --verbose "$file" || refuse 'strict verification'
    codesign --verify -R="identifier \"dev.tbhb.$name\"" "$file" || refuse 'identifier'
    codesign --verify -R="$developer_id" "$file" || refuse 'Developer ID certificate'
    codesign --verify -R="certificate leaf[subject.OU] = \"$team\"" "$file" || refuse 'team'
    details=$(codesign --display --verbose=2 "$file" 2>&1) || true
    grep -Eq 'flags=.*[,(]runtime[,)]' <<<"$details" || refuse 'hardened runtime'
    if virtualizes "$name"; then
      entitled=$(codesign --display --entitlements - --xml "$file" |
        plutil -extract 'com\.apple\.security\.virtualization' raw -expect bool -) || true
      [[ $entitled == true ]] || refuse 'virtualization entitlement'
    else
      # The key must be absent, whatever its value's type.
      shown=$(codesign --display --entitlements - --xml "$file") || refuse 'unreadable entitlements'
      [[ $shown != *'<key>com.apple.security.virtualization</key>'* ]] || refuse 'unwanted virtualization entitlement'
    fi
    # spctl assesses only app bundles. This asks Apple for the program's ticket.
    codesign --verify --check-notarization -R=notarized "$file" || refuse 'notarization'
  done
  return "$failed"
}

case $mode in
release)
  require "${certificate[@]}" "${notary[@]}"
  sign
  notarize
  check
  ;;
sign)
  require "${certificate[@]}"
  sign
  ;;
check) check ;;
*) echo "unknown mode $mode" >&2 && exit 2 ;;
esac
