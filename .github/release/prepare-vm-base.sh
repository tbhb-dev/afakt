#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# build DIR: build vm-base with unsigned packs and stage its modules for the signing runner.
# publish DIR SIGNED: attach the signed modules, then check every pack against the kernel's certificate.
# The Bazel target and its archive, such as amd64 or hyperv-amd64.
target=${IMAGE#vm-base-}
cert=images/kernel/production.pem
dir=${2:?work directory}
case $1 in
build)
  if [[ ! -s $cert ]]; then
    echo "::notice::Skipping $IMAGE publication because the production module certificate is absent. Keeping latest."
    exit 0
  fi
  .github/release/with-btf-tools.sh "${target##*-}" build "//images/vm-base:$target"
  mkdir -p "$dir"
  cp ".bazel-bin/images/vm-base/$target.tar" "$dir/unsigned.tar"
  python3 .github/release/module_signatures.py extract "$dir/unsigned.tar" "$dir/modules"
  echo sign=true >>"$GITHUB_OUTPUT"
  ;;
publish)
  signed=${3:?signed modules}
  mkdir -p "$dir/signed"
  python3 .github/release/module_signatures.py attach "$dir/unsigned.tar" "$signed" "$dir/signed/$target.tar"
  # verify_vm.py needs OpenSSL 4 on PATH: OpenSSL 3 cannot verify ML-DSA CMS signatures.
  if ! python3 .github/release/verify_vm.py "$dir/signed/$target.tar" "$cert"; then
    echo "::error::Refusing to publish $IMAGE because module packs failed signature verification. Keeping latest."
    exit 1
  fi
  echo publish=true >>"$GITHUB_OUTPUT"
  ;;
*) exit 2 ;;
esac
