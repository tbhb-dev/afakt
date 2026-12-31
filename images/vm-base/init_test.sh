#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Runs the step of init that keeps a boot's certificates in memory, in a folder,
# and checks that init formats no disk with a question.
set -eu

init=$PWD/images/vm-base/init
# A question on a console waits for good.
all=$(grep -c 'mkfs\.ext4 ' "$init")
forced=$(grep -c 'mkfs\.ext4 -qF -J size=64 ' "$init")
test "$all" = "$forced"
cd "$TEST_TMPDIR"
# The paths become relative, and mount only notes its arguments.
sed -n '/^run=/,/^fi$/{s|=/|=./|g;s| /| ./|g;s|mount -t|echo >mounted -t|;p;}' "$init" >step
grep -q 'cp -a \./guestconn ' step
# The guest program of the new image runs afakt-guest and names the entrypoint afakt-entrypoint.
grep -Fxq '[ ! -e /afakt-guest ] || cp /afakt-guest /new/sbin/afakt-guest' "$init"
sed -n '/^launcher=/,/^cp \/launch /p' "$init" >launcher_step
grep -q '^cp /launch ' launcher_step
sed 's| /| ./|g;s|"/|"\./|g' launcher_step >launcher_run
check_launcher() {
  rm -rf "l-$1" && mkdir -p "l-$1/new/usr/lib/afakt/container/bin"
  : >"l-$1/launch"
  [ "$1" = present ] || : >"l-$1/afakt-guest"
  (cd "l-$1" && sh -eu ../launcher_run)
  test -f "l-$1/new/usr/lib/afakt/container/bin/$2"
}
check_launcher present afakt-launch
check_launcher next afakt-entrypoint

# boot DIR AFAKT: run the step, which keeps the certificates below new/run/AFAKT.
boot() {
  rm -rf "$1" && mkdir "$1" "$1/new"
  cd "$1"

  # A host without certificates changes nothing.
  sh -eu ../step
  rmdir new
  mkdir new
  test ! -e mounted

  mkdir -m 700 guestconn
  (umask 077 && echo secret >guestconn/client.key)
  [ "$2" = afakt ] || : >afakt-guest
  sh -eu ../step
  echo "-t tmpfs -o size=64k,mode=0700,nosuid,nodev,noexec tmpfs ./new/run/$2" | cmp - mounted
  cmp guestconn/client.key "new/run/$2/guestconn/client.key"
  find "new/run/$2/guestconn" \( -type d -perm 700 -o -type f -perm 600 \) >private
  printf "new/run/$2/%s\n" guestconn guestconn/client.key | cmp - private
  cd ..
}
boot present afakt
boot next afakt-next

# step writes nothing when there is no console or a write fails, and succeeds.
sed -n '/^step() {/,/^}$/p' "$init" >stepfn
printf 'step missing %s/none\nstep full /dev/full\n' "$TEST_TMPDIR" >>stepfn
sh -eu stepfn 2>err
test ! -e none
test ! -s err
# Every step from the first disk mount to switch_root announces itself.
for want in "mount base" "mount work check" "umount work check" \
  "check scratch blank" "format scratch" "mount scratch" "mount overlay" \
  "mount work" "bind state" "bind tmp" "copy guest" "copy guestconn" \
  "move mounts" "switch_root"; do
  grep -qF "step \"$want\"" "$init"
done
