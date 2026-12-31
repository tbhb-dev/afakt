// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// removeStep is a word that the tests repeat.
const removeStep = "remove"

// The faults that faultNames gives.
var (
	errMainEnded = errors.New("main-process-ends-first")
	errDiskFull  = errors.New("mac-disk-full")
)

// faultNames names faults as the program's adapter does, and logs the faults of
// the worker's identity.
type faultNames struct{}

func (faultNames) MainProcessEndsFirst(err error) error {
	return fmt.Errorf("%w: %w", errMainEnded, err)
}

func (faultNames) DiskFull(err error) error { return fmt.Errorf("%w: %w", errDiskFull, err) }

func (faultNames) WorkerIdentity(ctx context.Context, log *slog.Logger, report IdentityFault) {
	state := "unresolved"
	if report.Resolved {
		state = "ended"
	}

	log.WarnContext(ctx, "fault", "state", state, "tries", report.Tries,
		"last_error", report.LastError)
}

// hypervisor is the one of a worker's computer.
type hypervisor struct {
	name string
	runs bool
}

func (h hypervisor) Name() string         { return h.name }
func (h hypervisor) RunsWorkloads() bool  { return h.runs }
func (hypervisor) IsolationLevel() string { return "" }

// hypervisorOf is what the drivers of a platform say.
func hypervisorOf(platform string) hypervisor {
	return map[string]hypervisor{
		"darwin_arm64": {"vz", true},
		"darwin_amd64": {"vz", true},
		"linux_amd64":  {"cloud-hypervisor", false},
		"linux_arm64":  {"", false},
	}[platform]
}
