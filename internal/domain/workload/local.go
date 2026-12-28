// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:tagliatelle // The CLI output uses snake case JSON fields.
package workload

import (
	"io"
	"net/netip"
	"strings"
	"time"
)

// MinFreeSpace is how many bytes the disk for workloads needs before one starts.
// A worker will use the same limit: docs/src/requirements/space-for-the-computer.yaml.
const MinFreeSpace = 10 << 30

// LocalState says whether a local workload's supervisor and main process are there.
type LocalState string

// States of a local workload.
const (
	LocalRunning LocalState = "running" // A process holds the workload, even while it boots.
	LocalExited  LocalState = "exited"  // Its main process has ended.
	LocalLost    LocalState = "lost"    // The supervisor ended first. The disks remain.
	LocalUnknown LocalState = "unknown" // The records don't say.
)

// LocalOptions are the settings of a new workload on this machine.
type LocalOptions struct {
	Image string // Empty means the default image.
	//exhaustruct:optional
	Disks DiskSizes
	//exhaustruct:optional
	LLMProfile string // The profile for model requests, as PROVIDER:NAME. Empty means none.
	//exhaustruct:optional
	Repository string // Path to a repository to copy into /workspace. Empty means none.
	//exhaustruct:optional
	AllowPrivate []netip.AddrPort // Private IPv4 ADDRESS:PORT targets to allow.

	//exhaustruct:optional
	Worker string // The worker that asked for the workload, if any.
}

// BundleInfo describes a bundle with the files of one commit of a repository.
type BundleInfo struct {
	Size       int64
	Source     string   // The commit in the person's repository.
	Commit     string   // The commit in the bundle, which has no parent.
	Format     string   // sha1 or sha256
	Submodules []string // Their paths. The bundle doesn't have their files.
}

// CommitFormat returns the format of a commit's whole ID in lowercase, sha1 or sha256. It
// returns "" for anything else.
func CommitFormat(commit string) string {
	const sha1, sha256 = 40, 64 // Digits.

	switch {
	case strings.Trim(commit, "0123456789abcdef") != "":
		return ""
	case len(commit) == sha1:
		return "sha1"
	case len(commit) == sha256:
		return "sha256"
	default:
		return ""
	}
}

// Bundle is a bundle whose Data has exactly Size bytes.
type Bundle struct {
	BundleInfo

	Data io.ReadSeeker
}

// LocalRun describes a workload launched for a foreground run.
type LocalRun struct {
	Options LocalOptions
	Command []string
	Remove  bool
	Streams Streams
}

// Local describes a workload on this machine.
type Local struct {
	ID         string     `json:"id"`
	State      LocalState `json:"state"`
	ExitCode   *int       `json:"exit_code,omitempty"`   // Unset while it runs, or if nobody knows it.
	Image      string     `json:"image,omitempty"`       // Empty only when a record is damaged.
	CreatedAt  time.Time  `json:"created_at,omitzero"`   // Zero only when a record is damaged.
	LLMProfile string     `json:"llm_profile,omitempty"` // The saved PROVIDER:NAME reference.
}

// LocalView describes one workload on this machine in detail. A field that no
// record gives is left empty.
type LocalView struct {
	Local

	ImageDigest string      `json:"image_digest,omitempty"`
	VMImage     string      `json:"vm_image,omitempty"` // With its digest.
	HasCommand  *bool       `json:"has_command,omitempty"`
	Command     []string    `json:"command,omitempty"` // May hold something private.
	Disks       []LocalDisk `json:"disks"`
	Folder      string      `json:"folder"`
	Log         string      `json:"log"`
	Damaged     []Damage    `json:"damaged,omitempty"`
}

// LocalDisk is one disk of a local workload.
type LocalDisk struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	UsedBytes int64  `json:"used_bytes"` // The blocks that it has on this machine.
}

// ErrPrivateTarget reports a value that isn't a plain private IPv4 address
// and nonzero port.
const ErrPrivateTarget Error = "needs a private IPv4 address (10.0.0.0/8, 172.16.0.0/12, " +
	"or 192.168.0.0/16) and a port, such as 10.0.0.5:5432"

// ParsePrivateTarget parses a plain private IPv4 address (RFC 1918) and a
// nonzero port.
func ParsePrivateTarget(text string) (netip.AddrPort, error) {
	target, err := netip.ParseAddrPort(text)
	if err != nil || !target.Addr().Is4() || !target.Addr().IsPrivate() || target.Port() == 0 {
		return netip.AddrPort{}, ErrPrivateTarget
	}

	return target, nil
}

// Damage names a record that couldn't be read.
type Damage struct {
	Record string `json:"record"` // Its path in the workload's folder.
	Reason string `json:"reason"`
}
