#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# The release's signing script against self-made certificates. Nothing here has
# Apple's Developer ID or a notarization ticket, so each run is refused for
# those, and must be refused for nothing else but the fault that it has.
set -euo pipefail

script=ci/release/macos-sign.sh
entitlements=images/vm-base/vz.plist
programs=(afakt afakt-server afakt-worker afakt-workload afaktup af-next afakt-next afakt-server-next afakt-worker-next afakt-workload-next afakt-workload-proxy-next afaktup-next)
# The programs that start virtual machines.
machines='afakt afakt-workload afakt-workload-next'
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
# A home of its own, so that the search list of whoever runs this isn't touched.
export HOME=$dir/home
mkdir -p "$HOME/Library/Preferences"

fail() {
  printf 'FAIL: %s\n%s\n' "$1" "${2:-}" >&2
  exit 1
}

# fresh: the programs as a build leaves them.
fresh() {
  local name
  for name in "${programs[@]}"; do
    mkdir -p "$dir/$name"
    rm -f "$dir/$name/$name-darwin_arm64"
    cp /usr/bin/true "$dir/$name/$name-darwin_arm64"
  done
}

# adhoc PREFIX ENTITLED PLIST [OPTION...]: sign each program ad hoc with an
# identifier under PREFIX. Those named in ENTITLED get the entitlements of PLIST.
adhoc() {
  local name prefix=$1 entitled=$2 plist=$3 entitle
  shift 3
  fresh
  for name in "${programs[@]}"; do
    entitle=()
    if [[ " $entitled " == *" $name "* ]]; then entitle=(--entitlements "$plist"); fi
    codesign --force --sign - --identifier "$prefix.$name" "$@" ${entitle[@]+"${entitle[@]}"} \
      "$dir/$name/$name-darwin_arm64"
  done
}

# selfmade TEAM: sign all through the script, with a new certificate of TEAM.
selfmade() {
  fresh
  # The system's openssl writes a .p12 that security can read.
  /usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -keyout "$dir/key" -out "$dir/cert" -days 1 \
    -subj "/CN=Developer ID Application: afakt test ($1)/OU=$1" \
    -addext keyUsage=critical,digitalSignature -addext extendedKeyUsage=critical,codeSigning 2>/dev/null
  /usr/bin/openssl pkcs12 -export -inkey "$dir/key" -in "$dir/cert" -out "$dir/p12" -passout pass:test
  p12=$(base64 -i "$dir/p12")
  APPLE_CERTIFICATE=$p12 APPLE_CERTIFICATE_PASSWORD=test bash "$script" sign "$dir"
}

# refused REASON...: the checks refuse the programs for these reasons only. A
# REASON of the form "NAME: REASON" is for that program alone.
refused() {
  local out name reason got expected=''
  if out=$(bash "$script" check "$dir" 2>&1); then
    fail "accepted, expected: $*" "$out"
  fi
  for name in "${programs[@]}"; do
    for reason; do
      if [[ $reason != *': '* ]]; then expected+="$name: $reason"$'\n'; fi
    done
  done
  for reason; do
    if [[ $reason == *': '* ]]; then expected+="$reason"$'\n'; fi
  done
  expected=$(printf %s "$expected" | sort)
  got=$(sed -n 's/^::error:://p' <<<"$out" | sort)
  [[ $got == "$expected" ]] || fail "expected only: $*" "$out"
}

fresh
if out=$(env -u APPLE_CERTIFICATE -u APPLE_CERTIFICATE_PASSWORD -u APPLE_NOTARY_KEY \
  -u APPLE_NOTARY_KEY_ID -u APPLE_NOTARY_ISSUER_ID bash "$script" release "$dir" 2>&1); then
  fail 'released without secrets' "$out"
fi
for secret in APPLE_CERTIFICATE APPLE_CERTIFICATE_PASSWORD APPLE_NOTARY_KEY APPLE_NOTARY_KEY_ID \
  APPLE_NOTARY_ISSUER_ID; do
  [[ " $out " == *" $secret "* ]] || fail "$secret isn't named" "$out"
done

unsigned=('Developer ID certificate' notarization)
lacking=('afakt: virtualization entitlement' 'afakt-workload: virtualization entitlement'
  'afakt-workload-next: virtualization entitlement')
unwanted=('afakt-server: unwanted virtualization entitlement'
  'afakt-worker: unwanted virtualization entitlement'
  'afaktup: unwanted virtualization entitlement'
  'af-next: unwanted virtualization entitlement'
  'afakt-next: unwanted virtualization entitlement'
  'afakt-server-next: unwanted virtualization entitlement'
  'afakt-worker-next: unwanted virtualization entitlement'
  'afakt-workload-proxy-next: unwanted virtualization entitlement'
  'afaktup-next: unwanted virtualization entitlement')
adhoc dev.tbhb "$machines" "$entitlements" --options runtime
refused "${unsigned[@]}" team
adhoc dev.other "$machines" "$entitlements" --options runtime
refused "${unsigned[@]}" team identifier
adhoc dev.tbhb "$machines" "$entitlements"
refused "${unsigned[@]}" team 'hardened runtime'
adhoc dev.tbhb '' "$entitlements" --options runtime
refused "${unsigned[@]}" team "${lacking[@]}"
adhoc dev.tbhb "${programs[*]}" "$entitlements" --options runtime
refused "${unsigned[@]}" team "${unwanted[@]}"
cat >"$dir/string-entitlement.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>com.apple.security.virtualization</key><string>true</string></dict></plist>
PLIST
adhoc dev.tbhb "${programs[*]}" "$dir/string-entitlement.plist" --options runtime
refused "${unsigned[@]}" team "${lacking[@]}" "${unwanted[@]}"
# Only a key gives an entitlement, and not a value with the same text.
sed 's|<key>.*</string>|<key>other</key><string>com.apple.security.virtualization</string>|' \
  "$dir/string-entitlement.plist" >"$dir/value.plist"
adhoc dev.tbhb "${programs[*]}" "$dir/value.plist" --options runtime
refused "${unsigned[@]}" team "${lacking[@]}"

security create-keychain -p kept "$dir/kept.keychain-db"
security list-keychains -d user -s "$dir/kept.keychain-db"
list=$(security list-keychains -d user)
selfmade ZPN2QQK4JQ
after=$(security list-keychains -d user)
[[ $after == "$list" ]] || fail 'the search list changed' "$after"
refused "${unsigned[@]}"
selfmade AAAAAAAAAA
refused "${unsigned[@]}" team

# Stand-ins for codesign, whose first MISSING calls fail with SAID, and for sleep.
mkdir "$dir/away"
cat >"$dir/away/codesign" <<'EOF2'
#!/bin/sh
echo call >>"$HOME/calls"
if [ "$(wc -l <"$HOME/calls")" -le "$MISSING" ]; then echo "$SAID" >&2; exit 1; fi
EOF2
printf '#!/bin/sh\n' >"$dir/away/sleep"
chmod +x "$dir/away/codesign" "$dir/away/sleep"
# attempts MISSING SAID CALLS: sign calls codesign CALLS times. Sets out and code.
attempts() {
  rm -f "$HOME/calls"
  code=0
  out=$(PATH=$dir/away:$PATH MISSING=$1 SAID=$2 APPLE_CERTIFICATE=$p12 APPLE_CERTIFICATE_PASSWORD=test \
    bash "$script" sign "$dir" 2>&1) || code=$?
  calls=$(wc -l <"$HOME/calls")
  [[ $calls -eq $3 ]] || fail "expected $3 calls of codesign" "$out"
}
away="Apple's timestamp server didn't answer"
for said in 'afakt: A timestamp was expected but was not found.' 'afakt: The timestamp service is not available.'; do
  attempts 1 "$said" $((${#programs[@]} + 1))
  [[ $code -eq 0 ]] || fail 'one missing timestamp ended the script' "$out"
  attempts 99 "$said" 4
  [[ $code -ne 0 && $out == *"$away"* ]] || fail 'no timestamp at all' "$out"
done
attempts 1 'afakt: resource fork, Finder information, or similar detritus not allowed' 1
[[ $code -ne 0 && $out != *"$away"* ]] || fail 'another error' "$out"

# A whole release, with a stand-in for notarytool that answers STATUS and exits
# with CODE. Only an accepted submission gets as far as the checks.
mkdir "$dir/bin"
cat >"$dir/bin/xcrun" <<'EOF2'
#!/bin/sh
if [ "$2" = log ]; then echo "Apple's log"; exit 0; fi
unzip -Z1 "$3" >"$HOME/submitted"
printf '{"id":"1","status":"%s"}' "$STATUS"
exit "$CODE"
EOF2
chmod +x "$dir/bin/xcrun"
# released STATUS CODE TEXT: the release fails, and says TEXT.
released() {
  local out
  fresh
  if out=$(PATH=$dir/bin:$PATH STATUS=$1 CODE=$2 APPLE_CERTIFICATE=$p12 APPLE_CERTIFICATE_PASSWORD=test \
    APPLE_NOTARY_KEY=key APPLE_NOTARY_KEY_ID=id APPLE_NOTARY_ISSUER_ID=issuer \
    bash "$script" release "$dir" 2>&1); then
    fail "released after $1" "$out"
  fi
  [[ $out == *"$3"* ]] || fail "expected: $3" "$out"
}
released Invalid 0 "Apple's log"
released Invalid 0 "didn't accept the programs (status: Invalid)"
released 'In Progress' 1 "didn't accept the programs (status: none)"
released Accepted 0 '::error::afakt: notarization'
# ditto can add a file of its own, such as ._afakt-darwin_arm64, for attributes.
submitted=$(sed -nE 's|^(\./)?([a-z-]+)-darwin_arm64$|\2|p' "$HOME/submitted" | sort)
expected=$(printf '%s\n' "${programs[@]}" | sort)
[[ $submitted == "$expected" ]] || fail 'submitted other programs' "$submitted"
