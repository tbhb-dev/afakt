// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	if !filepath.IsAbs(assets) {
		return fmt.Errorf("AFAKT_VM_ASSETS: %w", os.ErrInvalid)
	}

	exe, err := os.Executable()
	if err != nil {
		return errors.Join(err)
	}

	const dirMode = 0o700

	state := filepath.Join(assets, "run")

	//nolint:gosec // Absolute path selected by the operator.
	err = os.MkdirAll(state, dirMode)
	if err != nil {
		return errors.Join(err)
	}

	provider := vmprovider.Provider{
		Binary: filepath.Join(filepath.Dir(exe), "afakt-workload"),
		Assets: assets,
		State:  state,
		NAT:    true,
	}
	agents.VMProvider = provider
	agents.Leases = &leaseJournal{mu: sync.Mutex{}, path: filepath.Join(state, "leases.jsonl")}
	agents.Commands = imageCommands{}

	specs, err := provider.Running()
	if err != nil {
		return fmt.Errorf("discover workloads: %w", err)
	}

	for _, spec := range specs {
		err = activities.OpenWorkload(ctx, agents, spec, "")
		if err != nil {
			return fmt.Errorf("adopt workload: %w", err)
		}
	}

	return nil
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
		Env:  nil,
		Dir:  "",
		Args: []string{"test", "-w", "/workspace"},
	}
}

func (imageCommands) Harness(s execution.LaunchSpec) workload.Command {
	return workload.Command{TTY: false, Env: nil, Args: []string{s.Harness}, Dir: "/workspace"}
}

func (imageCommands) Collect(_ execution.LaunchSpec) workload.Command {
	return workload.Command{TTY: false, Env: nil, Dir: "", Args: []string{"test", "-d", "/result"}}
}
