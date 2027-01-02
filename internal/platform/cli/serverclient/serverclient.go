// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverclient selects the server for a command and formats commands that
// reach that server.
package serverclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"sync"
	"time"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/agentdetect"
	"go.tbhb.dev/afakt/internal/platform/agentheader"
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

	// detectLimit is how long the detection of an agent can hold up a command.
	detectLimit = 50 * time.Millisecond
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
	process       cli.Process
	flags         *pflag.FlagSet
	server        *sdk.Client                // The one that the command used, if it made one.
	remoteAddress string                     // The address of the saved sign-in, when used.
	remote        func() (sdk.Config, error) // Reads the saved sign-in once, if necessary.
	// agent returns the value of the Afakt-Agent header. It detects once.
	agent func() string
}

// New returns a session that reads the socket flag from flags and environment from process.
func New(process cli.Process, flags *pflag.FlagSet) *Session {
	return newSession(process, flags, agentdetect.Detect)
}

// detector is [agentdetect.Detect], or what a test puts in its place.
type detector func(getenv func(string) string) (agentdetect.Agent, bool)

func newSession(process cli.Process, flags *pflag.FlagSet, detect detector) *Session {
	agent := sync.OnceValue(func() string { return agentHeader(process.Getenv, detect) })

	return &Session{
		process:       process,
		flags:         flags,
		server:        nil,
		remoteAddress: "",
		remote:        nil,
		agent:         agent,
	}
}

// agentHeader says which agent runs the program, or nothing without one. A detection
// that panics or lasts past the limit gives nothing too, and the command goes on.
func agentHeader(getenv func(string) string, detect detector) string {
	answer := make(chan string, 1)

	go func() {
		header := ""

		defer func() {
			_ = recover()

			answer <- header
		}()

		found, ok := detect(getenv)
		if ok {
			header = agentheader.Format(agentheader.Claims{
				Harness: found.Harness, Session: found.Session, Subagent: found.Subagent,
				Model: found.Model, Effort: found.Effort, Surface: found.Surface,
			})
		}
	}()

	select {
	case header := <-answer:
		return header
	case <-time.After(detectLimit):
		return ""
	}
}

// UseRemote supplies the signed-in client configuration for commands without a socket.
// The caller supplies the sign-in reader without opening the store.
func (s *Session) UseRemote(load func() (sdk.Config, error)) {
	s.remote = sync.OnceValues(load)
}

// Client selects the server when a command runs, after its flags are parsed.
func (s *Session) Client() (*sdk.Client, error) {
	if s.server != nil {
		return s.server, nil
	}

	socket, err := socketPath(s.process, s.flags)
	config := sdk.Config{
		Address: "", Socket: socket, CheckPeer: SameUser, Timeout: 0, MaxAnswer: 0,
	}

	if errors.Is(err, errSocketRequired) && !s.flags.Changed(SocketFlag) && s.remote != nil {
		config, err = s.remote()
		s.remoteAddress = config.Address
	}

	if err != nil {
		return nil, err
	}

	config.Agent = s.agent()

	client, err := sdk.New(config)
	if err != nil {
		return nil, fmt.Errorf("make the client: %w", err)
	}

	s.server = client

	return client, nil
}

// Close releases an idle TLS connection at the end of a command.
func (s *Session) Close() {
	if s.server != nil {
		s.server.CloseIdleConnections()
	}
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
// line has the bare name. With a remote sign-in the program runs on the server's computer.
func (s *Session) SiblingInvocation(name string) string {
	if s.remote != nil {
		_, err := socketPath(s.process, s.flags)
		if errors.Is(err, errSocketRequired) && !s.flags.Changed(SocketFlag) {
			return shellword.Program(name)
		}
	}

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

	failure := s.connectionFailure(err)
	if failure != nil {
		return failure
	}

	return serverfailure.ExplainVersion(ctx, s.server, s.process.Version, err)
}

var errSocketRequired = cli.NewCodeError("socket-required",
	"Name the server's Unix socket with --"+SocketFlag+" or "+SocketVariable+
		". It's server.sock in the server's data folder.")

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
		return "", errSocketRequired
	case !filepath.IsAbs(socket):
		return "", cli.NewCodeError("socket-not-absolute", "--"+SocketFlag+" and "+
			SocketVariable+" take an absolute path, such as /path/to/data/server.sock.")
	}

	return socket, nil
}
