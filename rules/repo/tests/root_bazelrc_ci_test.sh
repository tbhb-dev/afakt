#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# The root .bazelrc imports the generated preset, so `--config=ci` sets the
# flags CI relies on. The test reads the rc file the way Bazel does (imports
# in place, then the config's lines) and checks that the effective
# `--config=ci` flags include the preset's. `bazel --announce_rc` prints
# exactly these flags.
#
# BAZELRC_RLOCATIONPATH is the root .bazelrc's runfiles path.
# PRESET_RLOCATIONPATH is the preset's runfiles path.

set -euo pipefail

rc=${TEST_SRCDIR:?}/${BAZELRC_RLOCATIONPATH:?}
preset=${TEST_SRCDIR:?}/${PRESET_RLOCATIONPATH:?}

failures=0

# effective: the root rc file's lines with each import replaced by the
# preset's lines.
effective=$(
  while IFS= read -r line; do
    if [[ $line == 'import %workspace%/rules/preset.bazelrc' ]]; then
      cat "$preset"
    else
      printf '%s\n' "$line"
    fi
  done <"$rc"
)

# expect_ci_flag FLAG: some common, build or test line for the ci config must
# set FLAG.
expect_ci_flag() {
  if ! grep -Eq "^(common|build|test):ci ${1}\$" <<<"$effective"; then
    echo "FAIL: --config=ci does not set $1" >&2
    failures=$((failures + 1))
  fi
}

# expect_flag FLAG: some common line without a config must set FLAG.
expect_flag() {
  if ! grep -Eq "^common ${1}\$" <<<"$effective"; then
    echo "FAIL: the root rc file does not set $1" >&2
    failures=$((failures + 1))
  fi
}

expect_ci_flag '--announce_rc'
expect_ci_flag '--flaky_test_attempts=2'
expect_ci_flag '--remote_download_outputs="?minimal"?'
expect_flag '--nosandbox_default_allow_network'
# Hosts with a read-only cache token use this config, so it must not upload.
last_upload=$(grep -E '^(common|build|test):ci --(no)?remote_upload_local_results$' <<<"$effective" | tail -n 1)
if [[ $last_upload != *' --noremote_upload_local_results' ]]; then
  echo 'FAIL: --config=ci turns uploads to the remote cache on' >&2
  failures=$((failures + 1))
fi

# Every workspace declaring Zig must use the shared downloader configuration.
root=${rc%/.bazelrc}
modules=$(find "$root" -name MODULE.bazel)
while IFS= read -r module; do
  if ! grep -Fq '"hermetic_cc_toolchain"' "$module"; then
    continue
  fi
  workspace=${module%/MODULE.bazel}
  config=$(sed -n 's/^common --downloader_config=//p' "$workspace/.bazelrc")
  if [[ -z $config || ! "$workspace/$config" -ef "$root/third_party/zig-downloader.cfg" ]]; then
    echo "FAIL: $module uses Zig without the shared downloader config" >&2
    failures=$((failures + 1))
  fi
done <<<"$modules"

if ((failures > 0)); then
  exit 1
fi
