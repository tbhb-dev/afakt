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
mkdir new
# The paths become relative, and mount only notes its arguments.
sed -n '/^if \[ -e \/guestconn \]/,/^fi$/{s| /| ./|g;s|mount -t|echo >mounted -t|;p;}' "$init" >step
grep -q 'cp .* ./new/run/afakt/' step

# A host without certificates changes nothing.
sh -eu step
rmdir new
mkdir new
test ! -e mounted

mkdir -m 700 guestconn
(umask 077 && echo secret >guestconn/client.key)
sh -eu step
echo '-t tmpfs -o size=64k,mode=0700,nosuid,nodev,noexec tmpfs ./new/run/afakt' | cmp - mounted
cmp guestconn/client.key new/run/afakt/guestconn/client.key
find new/run/afakt/guestconn \( -type d -perm 700 -o -type f -perm 600 \) >private
printf 'new/run/afakt/%s\n' guestconn guestconn/client.key | cmp - private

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
