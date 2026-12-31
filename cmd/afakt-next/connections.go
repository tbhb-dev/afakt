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
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// connections returns what the modules share: the client of the server. A command calls it
// when it runs, after the flags are parsed. Each request opens its own connection, so there's
// nothing to close.
func connections(process cli.Process, flags *pflag.FlagSet) func() (*sdk.Client, error) {
	return func() (*sdk.Client, error) {
		cfg, err := load(process, flags)
		if err != nil {
			return nil, err
		}

		client, err := sdk.New(sdk.Config{
			Address: "", Socket: cfg.Socket, CheckPeer: sameUser, Timeout: 0, MaxAnswer: 0,
		})
		if err != nil {
			return nil, fmt.Errorf("make the client: %w", err)
		}

		return client, nil
	}
}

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

		return sameUser(conn)
	}
}

// sameUser refuses a socket whose process runs as another user, because a request can hold
// a secret.
func sameUser(conn *net.UnixConn) error {
	return sockets.CheckPeer(conn)
}

// invocation returns the start of a command line that runs this program against the same
// server, as a shell reads it, for a message that a person pastes.
func invocation(process cli.Process, flags *pflag.FlagSet) func() string {
	return func() string {
		line := shellword.Program(process.Program)

		cfg, err := load(process, flags)
		if err == nil {
			line += " --" + socketFlag + " " + shellword.Quote(cfg.Socket)
		}

		return line
	}
}

// serverFlags returns the flags that a person gave to name the server, as a shell reads
// them and with a space before them, for a command that the person runs next on this
// computer. A socket from the variable needs none, because it reaches that command too.
func serverFlags(flags *pflag.FlagSet) func() string {
	return func() string {
		socket, err := flags.GetString(socketFlag)
		if err != nil || !flags.Changed(socketFlag) {
			return ""
		}

		return " --" + socketFlag + " " + shellword.Quote(socket)
	}
}
