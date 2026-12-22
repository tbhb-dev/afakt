// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// The embedded Temporal worker launches a sibling executable. Assets are
// provisioned by the operator on the same APFS volume as the private state.
func configureWorkloads(ctx context.Context, agents *activities.Agents) error {
	assets := os.Getenv("AFAKT_VM_ASSETS")
	if assets == "" {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return errors.Join(err)
	}

	state := filepath.Join(assets, "run")
	provider := vmprovider.Provider{
		Binary: filepath.Join(filepath.Dir(exe), "afakt-workload"),
		Assets: assets,
		State:  state,
	}
	agents.Workloads.VMProvider = provider
	agents.Workloads.Leases = &leaseJournal{
		mu:   sync.Mutex{},
		path: filepath.Join(state, "leases.jsonl"),
	}
	agents.Commands = imageCommands{}

	specs, stranded, err := provider.Running()
	if err != nil {
		return fmt.Errorf("discover workloads: %w", err)
	}

	return adopt(ctx, agents.Workloads, provider.Folder, specs, stranded)
}

// adopt serves the live workloads and reports the others: none stops the worker.
func adopt(
	ctx context.Context, workloads *activities.Workloads, folder func(workloadID string) string,
	specs []workload.WorkloadSpec, stranded []vmprovider.Stranded,
) error {
	for _, left := range stranded {
		var workloadID string

		if left.Dead {
			err := activities.MarkLost(ctx, workloads, func(id string) bool {
				if folder(id) == left.Dir {
					workloadID = id
				}

				return id == workloadID
			})
			if err != nil {
				return fmt.Errorf("mark workload %q lost: %w", workloadID, err)
			}
		}

		slog.WarnContext(ctx, "workload not adopted: its disks are kept",
			"workload", workloadID, "folder", left.Dir, "reason", left.Reason)
	}

	for _, spec := range specs {
<<<<<<< HEAD
		// Independent workloads are recovered by their create activity.
		if spec.Labels["afakt.resource"] == "true" {
			continue
		}

		err = activities.OpenWorkload(ctx, agents.Workloads, spec, "")
=======
		err := activities.OpenWorkload(ctx, workloads, spec, "")
>>>>>>> origin/main
		if err != nil {
			slog.WarnContext(ctx, "workload not adopted",
				"workload", spec.Labels["afakt.workload"], "reason", err)
		}
	}

	return errors.Join(ctx.Err())
}

type leaseJournal struct {
	mu   sync.Mutex
	path string
}

func (j *leaseJournal) RecordLease(
	_ context.Context,
	lease workload.Lease,
	action workload.Action,
) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	const private = 0o600

	file, err := os.OpenFile(j.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, private)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = file.Close() }()

	err = json.NewEncoder(file).Encode(struct { //nolint:musttag // Internal lease journal.
		Lease  workload.Lease
		Action workload.Action
	}{lease, action})

	return errors.Join(err)
}

// The workload image supplies the harness. Never interpolate launch data into shell source.
type imageCommands struct{}

func (imageCommands) Prepare(_ execution.LaunchSpec) workload.Command {
	return workload.Command{
		TTY:  false,
		Size: nil,
		Env:  nil,
		Dir:  "",
		Args: []string{"test", "-w", "/workspace"},
	}
}

func (imageCommands) Harness(s execution.LaunchSpec) workload.Command {
	return workload.Command{
		TTY:  false,
		Size: nil,
		Env:  nil,
		Args: []string{s.Harness},
		Dir:  "/workspace",
	}
}

func (imageCommands) Collect(_ execution.LaunchSpec) workload.Command {
	return workload.Command{
		TTY:  false,
		Size: nil,
		Env:  nil,
		Dir:  "",
		Args: []string{"test", "-d", "/result"},
	}
}
