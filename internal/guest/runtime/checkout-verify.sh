#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# The guest runs this after repository.sh, with the same arguments: the folder,
# the format, and the commit. The exit status of the checkout alone isn't
# enough: HEAD has to be the commit, and the files have to match it.
set -eu
unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_OBJECT_DIRECTORY \
  GIT_CONFIG_PARAMETERS
cd "$1"
repo() {
  command git --git-dir=.git --work-tree=. -c core.hooksPath=/dev/null \
    -c core.fsmonitor=false -c core.untrackedCache=false "$@"
}
differs() {
  echo "the checkout doesn't match the commit: $1" >&2
  exit 93
}
head=$(repo rev-parse --verify -q 'HEAD^{commit}') || exit 92
[ "$head" = "$3" ] || exit 92
# An index without the files' times and sizes makes Git read each file again.
repo read-tree "$3"
repo update-index -q --refresh
if ! repo diff-files --quiet; then
  # A commit can have line ends that its own attributes would change. Then the
  # files have to be the commit's bytes, which a Git without attributes compares.
  GIT_ATTR_SOURCE=$(repo hash-object -t tree /dev/null)
  export GIT_ATTR_SOURCE
  repo update-index -q --refresh
  repo diff-files --quiet || differs "a file has other content"
  unset GIT_ATTR_SOURCE
fi
others=$(repo ls-files --others)
[ -z "$others" ] || differs "more files: $others"
[ ! -e .git/copy.bundle ] || differs "the bundle is still there"
