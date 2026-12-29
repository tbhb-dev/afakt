// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/folders"
)

var errNoManagedFolder = errors.New("no folder for the workloads from the server")

// Server reaches the folders of the workloads from the server on this computer,
// for the named worker that keeps them.
type Server struct {
	// Folders resolves the folders for workloads. Each call of a method asks once.
	Folders func(context.Context) (folders.Folders, error)
}

// Scan looks at each folder, and changes nothing. A list that may lack a start
// says why.
func (s Server) Scan(ctx context.Context) worker.Folders {
	provider, err := s.open(ctx)
	if err != nil {
		var none worker.Folders

		none.Unread = []error{err}

		return none
	}

	return provider.Starts(ctx)
}

// Clean deletes what the supervisor of a dead start has left.
func (s Server) Clean(ctx context.Context, start worker.Folder) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Clean(start.Dir)
}

// Answered records the server's last word about a start in its folder.
func (s Server) Answered(ctx context.Context, start worker.Folder, answer string) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Answered(start, answer)
}

// Held returns the starts whose virtual machine isn't proven gone. They take
// room like a launch does.
func (s Server) Held(ctx context.Context) (workload.Locks, error) {
	found := s.Scan(ctx)

	var locks workload.Locks

	for _, start := range found.Starts {
		if !start.Gone {
			locks.Held = append(locks.Held, start.WorkloadID)
		}
	}

	locks.Unread = errors.Join(found.Unread...)

	return locks, nil
}

func (s Server) open(ctx context.Context) (vmprovider.Provider, error) {
	paths, err := s.Folders(ctx)
	if err == nil && paths.Managed == "" {
		err = errNoManagedFolder
	}

	if err != nil {
		var none vmprovider.Provider

		return none, errors.Join(err)
	}

	return managed(paths), nil
}

// managed is the provider of the workloads from the server in paths.
func managed(paths folders.Folders) vmprovider.Provider {
	var provider vmprovider.Provider

	provider.Assets, provider.State, provider.Logs = paths.Assets, paths.Managed, paths.ManagedLogs
	provider.Cache, provider.Sockets, provider.Link = paths.Cache, paths.Runtime, paths.Link
	provider.Managed = true

	return provider
}
