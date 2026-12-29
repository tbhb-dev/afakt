// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"cmp"
	"fmt"
	"path/filepath"
)

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	SystemConfig, UserConfig            string
	ServiceState, ServiceLogs           string
	Assets, State, Logs, Cache, Runtime string
	// Managed and ManagedLogs are for the workloads from the server, as State and
	// Logs are for local ones. Only [Resolver.Local] sets them.
	Managed, ManagedLogs string
	Store                string // The server's database folder.
	Link                 string // The socket for supervisors. Empty means none.
	Socket               string // The server's default socket. Empty means none.
}

// Own returns the operator's own folder for the assets, with the database in
// it, or no folders at all.
func Own(assets Assets) Folders {
	var folders Folders

	if own := cmp.Or(assets.Env, assets.File); own != "" {
		folders.Assets, folders.Store = own, filepath.Join(own, "run")
	}

	return folders
}

// managedFolder is the name of the folder of the workloads from the server, for
// their state and for their logs.
const managedFolder = "managed"

// besideLocal puts the state of the workloads from the server beside that of local
// ones, and their logs in a folder of their own. Without a folder for logs, each
// workload's state has its log.
func (f *Folders) besideLocal() {
	if f.State != "" {
		f.Managed = filepath.Join(filepath.Dir(f.State), managedFolder)
	}

	if f.Logs != "" {
		f.ManagedLogs = filepath.Join(f.Logs, managedFolder)
	}
}

// workloads resolves the folders for local workloads, as far as all systems agree.
// In the operator's own folder for the assets, their state is in a folder of its
// own, and they have no logs.
func workloads(lookup Lookup, assets Assets) (Folders, error) {
	folders, err := resolve(lookup, assets, true)
	if err != nil {
		return folders, err
	}

	own := Own(assets)
	if own.Assets == "" {
		return folders, nil
	}

	folders.Assets, err = filepath.Abs(own.Assets)
	if err != nil {
		return folders, fmt.Errorf("find the folder for the assets: %w", err)
	}

	folders.State, folders.Logs = filepath.Join(folders.Assets, "local"), ""

	return folders, nil
}
