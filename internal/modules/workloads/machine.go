// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

// Machine is what a VM boots with. The paths are on the host.
type Machine struct {
	Kernel, Initrd, CommandLine string
	VCPUs                       int
	MemoryBytes                 int64
	Disks                       []Disk
	GuestPort                   uint32 // The VM socket port that the guest dials.
}

// Disk is a raw disk image attached at boot. The guest finds it by the serial
// "afakt-" followed by Name.
type Disk struct {
	Name, Path string
	ReadOnly   bool
}

// VMExit reports how a VM ended.
type VMExit struct {
	Status int // The VMM's exit status. A signal adds 128.
	Reason VMExitReason
}

// VMExitReason says why a VM ended.
type VMExitReason string

// Reasons for the end of a VM.
const (
	VMStopped   VMExitReason = "guest stopped" // Poweroff, reboot or a guest panic.
	VMDestroyed VMExitReason = "destroyed"
	VMFailed    VMExitReason = "VMM failed"
)
