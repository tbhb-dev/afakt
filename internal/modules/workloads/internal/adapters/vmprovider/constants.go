// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import "time"

// FirstBoot runs as PID 1 before /init and formats a blank workspace disk that
// the host marked new. It starts with a space, stays on one line of printable
// ASCII (Cloud Hypervisor refuses line breaks), and nothing may follow it on
// the kernel command line. It uses /guest disk so it works with disk serials or
// Hyper-V LUNs.
const FirstBoot = ` rdinit=/bin/busybox -- sh -c "` +
	`set -eu; b=/bin/busybox; ` +
	`$b mount -t proc none /proc; $b mount -t sysfs sys /sys; $b mount -t devtmpfs dev /dev; ` +
	`work=$(/guest disk work); base=$(/guest disk base); ` +
	`$b mount -t erofs -o ro $base /base; ` +
	`LD_LIBRARY_PATH=/base/lib:/base/usr/lib /base/sbin/mkfs.ext4 -qF -J size=64 $work; ` +
	`$b umount /base; $b umount /dev; $b umount /sys; $b umount /proc; ` +
	`exec /init"`

// SaveLimit is the longest that a save may take.
const SaveLimit = 10 * time.Second
