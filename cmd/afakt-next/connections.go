// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// workerFolderVariable names the folder of the worker on this computer, as
// afakt-worker-next reads it. Its local API is on a socket in that folder.
const workerFolderVariable = serverclient.EnvPrefix + "STORAGE_ASSETS"

// worker returns the client of the worker on this computer whose folder is folder.
func worker(folder string) (*sdk.Client, error) {
	socket := filepath.Join(folder, workloads.WorkerSocket)

	err := folders.CheckSocket(socket)
	if err != nil {
		return nil, cli.NewCodeError("worker-folder-too-long", "The path of the worker's "+
			"folder is too long for a socket in it, so no worker can run there.")
	}

	client, err := sdk.New(sdk.Config{
		Address: "", Socket: socket, CheckPeer: ownWorker(folder), Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		return nil, fmt.Errorf("make the client of the worker: %w", err)
	}

	return client, nil
}

// ownWorker refuses a socket where somebody else could listen, because a join holds a
// secret. Linux and macOS say who listens. Windows doesn't, so there the access list of
// the folder is the check, which the worker's server makes at its start too.
func ownWorker(folder string) func(*net.UnixConn) error {
	return func(conn *net.UnixConn) error {
		err := sockets.CheckFolder(folder)
		if err != nil {
			return fmt.Errorf("%w: %w", os.ErrPermission, err)
		}

		return serverclient.SameUser(conn)
	}
}

// serverFlags returns the flags that a person gave to name the server, as a shell reads
// them and with a space before them, for a command that the person runs next on this
// computer. A socket from the variable needs none, because it reaches that command too.
func serverFlags(flags *pflag.FlagSet) func() string {
	return func() string {
		socket, err := flags.GetString(serverclient.SocketFlag)
		if err != nil || !flags.Changed(serverclient.SocketFlag) {
			return ""
		}

		return " --" + serverclient.SocketFlag + " " + shellword.Quote(socket)
	}
}
