#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# The guest runs this in front of repository.sh, in one shell. It gets the same
# arguments, and gives each way to fail an exit status of its own, which
# checkout_linux.go reads.
unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_OBJECT_DIRECTORY \
  GIT_CONFIG_PARAMETERS
command -v git >/dev/null 2>&1 || exit 90
git() {
  command git "$@" && return
  case $1 in
  bundle) exit 91 ;;
  # $4 is the commit. It isn't in the bundle, or Git failed at something else.
  read-tree) command git cat-file -e "$4^{commit}" 2>/dev/null || exit 92 ;;
  esac
  exit 93
}
