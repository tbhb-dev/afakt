// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	socketFlag = "socket"
	// envPrefix starts each environment variable of this program. A -next program shares
	// none with a present one.
	envPrefix = "AFAKT_NEXT_"
	// socketVariable names the server's socket when --socket doesn't.
	socketVariable = envPrefix + "SOCKET"
	// workerFolderVariable names the folder of the worker on this computer, as
	// afakt-worker-next reads it. Its local API is on a socket in that folder.
	workerFolderVariable = envPrefix + "STORAGE_ASSETS"
)

type config struct {
	Socket string // the absolute path of the server's Unix socket
}

func addFlags(flags *pflag.FlagSet) {
	flags.String(socketFlag, "",
		"Absolute path of the server's Unix socket (or set "+socketVariable+")")
}

// load returns the configuration from the parsed flags and the environment of process. The new
// server has no default folder yet, so the socket has no default either.
func load(process cli.Process, flags *pflag.FlagSet) (config, error) {
	socket := process.Getenv(socketVariable)

	if flags.Changed(socketFlag) {
		value, err := flags.GetString(socketFlag)
		if err != nil {
			return config{}, fmt.Errorf("read --%s: %w", socketFlag, err)
		}

		socket = value
	}

	switch {
	case socket == "":
		return config{}, cli.NewCodeError("socket-required",
			"Name the server's Unix socket with --"+socketFlag+" or "+socketVariable+
				". It's server.sock in the server's data folder.")
	case !filepath.IsAbs(socket):
		return config{}, cli.NewCodeError("socket-not-absolute", "--"+socketFlag+" and "+
			socketVariable+" take an absolute path, such as /path/to/data/server.sock.")
	}

	return config{Socket: socket}, nil
}
