// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"context"
	"fmt"

	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"golang.org/x/sys/unix"
)

// guestMemory is what the guest keeps for its kernel, process 1, containerd and
// its shim, and the starts of commands. In a full guest with 6 GiB, they needed
// 174 MiB beside 700 programs, and 222 MiB beside 23,000. The kernel starts to
// take memory back when less than 25 MiB are free.
const guestMemory = 384 << 20

// memoryLimit is how many bytes of the guest's total a container can use. A very
// small guest shares its memory equally.
func memoryLimit(total uint64) uint64 {
	return total - min(guestMemory, total/2) //nolint:mnd // Half of it.
}

// limitMemory limits the container's cgroup, which its commands share. When they
// use it up, the kernel ends one of them, and never a program of the guest.
// Without the limit, the guest's own programs run short too, and it hangs.
func limitMemory(
	ctx context.Context, caller oci.Client, meta *containers.Container, spec *oci.Spec,
) error {
	var info unix.Sysinfo_t

	err := unix.Sysinfo(&info)
	if err != nil {
		return fmt.Errorf("read the guest's memory: %w", err)
	}

	limit := memoryLimit(info.Totalram * uint64(info.Unit))

	return oci.WithMemoryLimit(limit)(ctx, caller, meta, spec)
}
