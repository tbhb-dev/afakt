#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

case "$1" in
--version) echo '1.2.3 (fixture)' ;;
inspect)
  [ "$HOME" = "$EXTRA" ] && [ "$TMPDIR" = "$HOME/tmp" ] &&
    [ "$PWD" -ef "$HOME/work" ] && [ "$PATH" = '/usr/bin:/bin:/usr/sbin:/sbin' ] &&
    [ "$LANG" = 'en_US.UTF-8' ] && [ -z "${PARENT_PRIVATE+x}" ] &&
    ! read -r _ || exit 8
  echo 'ok'
  echo 'private-fixture-text' >&2
  exit 7
  ;;
overflow) head -c 1048577 /dev/zero ;;
child | wait)
  echo 'ok'
  /bin/sh -c 'trap "" TERM HUP; echo $$ > "$HOME/child"; sleep 60' &
  while [ ! -s "$HOME/child" ]; do :; done
  if [ "$1" = wait ]; then wait; fi
  ;;
esac
