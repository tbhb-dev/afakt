// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// FirstBoot runs as PID 1 before /init and formats a blank workspace disk that
// the host marked new. It starts with a space, stays on one line of printable
// ASCII (Cloud Hypervisor refuses line breaks), and nothing may follow it on
// the kernel command line. It uses /guest disk so it works with disk serials or
// Hyper-V LUNs.
const FirstBoot = ` rdinit=/bin/busybox -- sh -c "` +
	`set -eu; b=/bin/busybox; ` +
	//nolint:dupword // mount takes type and source both named proc.
	`$b mount -t proc proc /proc; $b mount -t sysfs sys /sys; $b mount -t devtmpfs dev /dev; ` +
	`work=$(/guest disk work); base=$(/guest disk base); ` +
	`$b mount -t erofs -o ro $base /base; ` +
	`LD_LIBRARY_PATH=/base/lib:/base/usr/lib /base/sbin/mkfs.ext4 -qF -J size=64 $work; ` +
	`$b umount /base; $b umount /dev; $b umount /sys; $b umount /proc; ` +
	`exec /init"`
