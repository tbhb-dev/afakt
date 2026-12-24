#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# test-amd64.sh: build vm-base for amd64 from this checkout, sign its modules
# with a throwaway key and boot it with the Linux boot test.
#
# Run it only in a disposable checkout: it replaces the kernel's certificate,
# images/kernel/production.pem, until it exits. The image trusts the throwaway
# key, so never publish what this makes.
#
# The boot needs what CI's does (.github/workflows/ci.yml): /dev/kvm,
# bubblewrap and a systemd user session. The build needs an Ubuntu amd64 host
# with Docker and the tools that build a guest kernel.
cd "$(dirname "$0")/../.."

# Before the build, which takes long.
if [[ ! -r /dev/kvm || ! -w /dev/kvm ]] || ! command -v bwrap >/dev/null ||
  [[ ! -S /run/user/$UID/bus ]]; then
  echo "needs read and write access to /dev/kvm, bubblewrap and a systemd user session" >&2
  exit 1
fi

# Not in /tmp, which a Bazel sandbox hides from the build.
work=$(mktemp -d "${RUNNER_TEMP:-/var/tmp}/vm-base.XXXXXXXX")
export RUNNER_TEMP=${RUNNER_TEMP:-$work}
certificate=images/kernel/production.pem
cp "$certificate" "$work/production.pem"
trap 'cp "$work/production.pem" "$certificate" ||
  { echo "copy $work/production.pem to $certificate by hand" >&2; exit 1; }
rm -rf "$work"' EXIT

.github/release/sign-test-vm-base.sh key "$work/key"
.github/release/with-btf-tools.sh amd64 build --action_env=DOCKER_HOST //images/vm-base:amd64
archive=$work/amd64.tar
cp .bazel-bin/images/vm-base/amd64.tar "$archive"
openssl=$(.github/release/openssl4.sh "$work/openssl")
PATH=$openssl:$PATH .github/release/sign-test-vm-base.sh sign "$work/key" "$archive"

bazelisk test --nocache_test_results --test_output=all --test_arg=-test.v \
  --test_env=AFAKT_VM_BASE="$archive" \
  //internal/adapter/outbound/cloudhypervisor/boottest:boottest_test
