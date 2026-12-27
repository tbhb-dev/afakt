#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs shell_select.sh on a tree with script extensions, extensionless
# shebangs (including CRLF and no trailing newline), and non-script files.

set -euo pipefail

select_sh="$PWD/$1"
tree="$TEST_TMPDIR/tree"
out="$TEST_TMPDIR/out"
mkdir -p "$tree/sub"

touch "$tree/ext.sh" "$tree/ext.bash" "$tree/ext.bats" "$tree/empty"
printf '#!/bin/sh\necho ok\n' >"$tree/sh_script"
printf '#!/usr/bin/env -S bash -e\necho ok\n' >"$tree/env_s_bash"
printf '#!/bin/dash\r\necho ok\r\n' >"$tree/crlf_dash"
printf '#!/usr/bin/env bats' >"$tree/no_newline_bats"
printf '#!/bin/ksh\n' >"$tree/sub/ksh_script"
printf '#!/usr/bin/env python3\nprint(1)\n' >"$tree/py_script"
printf '#!/bin/shell\n' >"$tree/not_shell_ext"
printf ' #!/bin/sh\n' >"$tree/leading_space"
printf '\000binary\000#!/bin/sh\n' >"$tree/binary_file"
printf '#!/bin/sh\n' >"$tree/skip.sh"

cd "$tree"
"$select_sh" --exclude 'skip.sh' -- printf '%s\n' >"$out"

expected=$'shell_select: 8 scripts: crlf_dash env_s_bash ext.bash ext.bats ext.sh no_newline_bats sh_script sub/ksh_script
crlf_dash
env_s_bash
ext.bash
ext.bats
ext.sh
no_newline_bats
sh_script
sub/ksh_script'

actual=$(cat "$out")
if [[ $actual != "$expected" ]]; then
  echo "FAIL: unexpected output:" >&2
  printf '%s\n' "$actual" >&2
  echo "expected:" >&2
  printf '%s\n' "$expected" >&2
  exit 1
fi
