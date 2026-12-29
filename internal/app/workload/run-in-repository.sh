#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# The first $1 bytes of the input are the bundle, and the command gets the rest. One
# byte of output comes before the command's own, and says that the checkout is done.
set -eu
size=$1 folder=$2 format=$3 commit=$4 copy=$5
shift 5
# If head fails, the bundle is too short, and the copy refuses it.
{ head -c "$size" || true; } | env GIT_LFS_SKIP_SMUDGE=1 GIT_TERMINAL_PROMPT=0 LC_ALL=C \
  /bin/sh -c "$copy" sh "$folder" "$format" "$commit" >&2
cd "$folder"
echo
exec "$@"
