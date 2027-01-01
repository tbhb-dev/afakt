// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverclient shares the server socket configuration, peer check,
// invocation formatting, and server version explanation between command-line programs.
package serverclient

import (
	"context"
	"fmt"
	"net"
	"path/filepath"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/program"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	// EnvPrefix starts each environment variable of a -next command-line program.
	// A -next program shares none with a present one.
	EnvPrefix = "AFAKT_NEXT_"
	// SocketFlag names the server's Unix socket on the command line.
	SocketFlag = "socket"
	// SocketVariable names the server's socket when --socket doesn't.
	SocketVariable = EnvPrefix + "SOCKET"
)

// AddFlags registers the server socket flag on flags.
func AddFlags(flags *pflag.FlagSet) {
	flags.String(SocketFlag, "",
		"Absolute path of the server's Unix socket (or set "+SocketVariable+")")
}

// SameUser refuses a socket whose process runs as another user, because a request can hold
// a secret.
func SameUser(conn *net.UnixConn) error {
	return sockets.CheckPeer(conn)
}

// Session holds the server connection wiring for one command-line invocation.
type Session struct {
	process cli.Process
	flags   *pflag.FlagSet
	server  *sdk.Client // The one that the command used, if it made one.
}

// New returns a session that reads the socket flag from flags and environment from process.
func New(process cli.Process, flags *pflag.FlagSet) *Session {
	return &Session{process: process, flags: flags, server: nil}
}

// Client returns the client of the server, checking that the listener is the same user.
// A command calls it when it runs, after the flags are parsed. Each request opens its own
// connection, so there's nothing to close.
func (s *Session) Client() (*sdk.Client, error) {
	socket, err := socketPath(s.process, s.flags)
	if err != nil {
		return nil, err
	}

	client, err := sdk.New(sdk.Config{
		Address: "", Socket: socket, CheckPeer: SameUser, Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		return nil, fmt.Errorf("make the client: %w", err)
	}

	s.server = client

	return client, nil
}

// Invocation returns the start of a command line that runs this program against the same
// server, as a shell reads it, for a message that a person pastes.
func (s *Session) Invocation() string {
	return s.InvocationFor(s.process.Program)
}

// InvocationFor returns the start of a command line that runs name against the same
// server, as a shell reads it, for a message that a person pastes.
func (s *Session) InvocationFor(name string) string {
	line := shellword.Program(name)

	socket, err := socketPath(s.process, s.flags)
	if err == nil {
		line += " --" + SocketFlag + " " + shellword.Quote(socket)
	}

	return line
}

// SiblingInvocation is [Session.InvocationFor] the program called name beside the running
// one, so that the line works without that program on the path. If it can't be found, the
// line has the bare name.
func (s *Session) SiblingInvocation(name string) string {
	path, err := program.Find(name)
	if err != nil {
		path = name
	}

	return s.InvocationFor(path)
}

// ExplainVersion explains err if another version of the server caused it.
func (s *Session) ExplainVersion(ctx context.Context, err error) error {
	if err == nil || s.server == nil {
		return err
	}

	return serverfailure.ExplainVersion(ctx, s.server, s.process.Version, err)
}

// socketPath returns the server's socket path from the parsed flags and the environment
// of process. The new server has no default folder yet, so the socket has no default either.
func socketPath(process cli.Process, flags *pflag.FlagSet) (string, error) {
	socket := process.Getenv(SocketVariable)

	if flags.Changed(SocketFlag) {
		value, err := flags.GetString(SocketFlag)
		if err != nil {
			return "", fmt.Errorf("read --%s: %w", SocketFlag, err)
		}

		socket = value
	}

	switch {
	case socket == "":
		return "", cli.NewCodeError("socket-required",
			"Name the server's Unix socket with --"+SocketFlag+" or "+SocketVariable+
				". It's server.sock in the server's data folder.")
	case !filepath.IsAbs(socket):
		return "", cli.NewCodeError("socket-not-absolute", "--"+SocketFlag+" and "+
			SocketVariable+" take an absolute path, such as /path/to/data/server.sock.")
	}

	return socket, nil
}
