#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# vm-base's kernel refuses unsigned modules, and only the signing runner holds
# the production key. A boot test image trusts a throwaway key instead. Never
# publish an image made this way.
#
# key DIR: make the key in DIR and pin its certificate in this checkout, before
#   the build.
# sign DIR TAR: sign TAR's modules with that key, replace TAR, and delete the key.
#   TAR keeps its NAME.tar, and openssl on PATH must be OpenSSL 4: see openssl4.sh.
here=$(cd "$(dirname "$0")" && pwd)
dir=${2:?key directory}
case $1 in
key)
  mkdir -p "$dir"
  # The subject and extensions of images/kernel/production.pem.
  openssl req -new -x509 -newkey ML-DSA-65 -nodes -days 2 \
    -subj '/CN=afakt guest kernel modules' \
    -addext 'basicConstraints=critical,CA:FALSE' \
    -addext 'keyUsage=critical,digitalSignature' \
    -keyout "$dir/key.pem" -out "$dir/cert.pem"
  cp "$dir/cert.pem" "$here/../../images/kernel/production.pem"
  ;;
sign)
  image=${3:?vm-base archive}
  name=${image##*/}
  python3 -I "$here/module_signatures.py" extract "$image" "$dir/modules"
  modules=$(find "$dir/modules" -type f -name '*.ko')
  while read -r module; do
    # The kernel rejects signed attributes on ML-DSA signatures.
    openssl cms -sign -binary -noattr -nocerts -md sha512 -outform DER \
      -signer "$dir/cert.pem" -inkey "$dir/key.pem" -in "$module" -out "$dir/signature"
    size=$(wc -c <"$dir/signature")
    hex=$(printf '%08x' "$size")
    # struct module_signature: PKCS#7 type, then the big-endian signature length.
    {
      cat "$dir/signature"
      printf '\0\0\002\0\0\0\0\0'
      printf '%b' "\\x${hex:0:2}\\x${hex:2:2}\\x${hex:4:2}\\x${hex:6:2}"
      printf '~Module signature appended~\n'
    } >>"$module"
  done <<<"$modules"
  mkdir "$dir/signed"
  python3 -I "$here/module_signatures.py" attach "$image" "$dir/modules" "$dir/signed/$name"
  python3 -I "$here/verify_vm.py" "$dir/signed/$name" "$dir/cert.pem"
  mv -f "$dir/signed/$name" "$image"
  rm -rf "$dir"
  ;;
*) exit 2 ;;
esac
