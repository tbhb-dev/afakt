// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"net/netip"
)

// The workload proxy sends the supervisor of its workload a fixed set of messages. The guest writes the text in them,
// so each has a limit on its size.

// ProxyMessageKind is what a message of the workload proxy says.
type ProxyMessageKind string

// The kinds of message, each with the fields of a [ProxyMessage] that it has.
const (
	// ProxySignedIn says that the guest has signed in. It has the Certificate, and comes first.
	ProxySignedIn ProxyMessageKind = "signedIn"
	// ProxyOutput has Data of the main process's Stream.
	ProxyOutput ProxyMessageKind = "output"
	// ProxyOutputGap says that the guest dropped some of the output.
	ProxyOutputGap ProxyMessageKind = "outputGap"
	// ProxyOutputEnd says that no output follows. A Problem says why some may be missing.
	ProxyOutputEnd ProxyMessageKind = "outputEnd"
	// ProxyExited says that the main process has ended. It has the Code, or a Problem, or neither if the guest lost
	// the code.
	ProxyExited ProxyMessageKind = "exited"
	// ProxyDisconnected says that the guest's connection has ended, and comes last. It has a Problem if the guest
	// broke the protocol, or never signed in.
	ProxyDisconnected ProxyMessageKind = "disconnected"
	// ProxyConnect asks for a connection to the server.
	ProxyConnect ProxyMessageKind = "connect"
	// ProxyRefused says that the server has refused one of the proxy's tokens.
	ProxyRefused ProxyMessageKind = "refused"
)

// The limits on a message.
const (
	// MaxProxyLine is the most bytes of one message on the wire, with its newline.
	MaxProxyLine = 64 << 10
	// MaxProxyData is the most bytes of output in one message.
	MaxProxyData = 32 << 10
	// MaxProxyCertificate is the most bytes of the certificate.
	MaxProxyCertificate = 8 << 10
	// MaxProxyProblem is the most bytes of a problem, and of the message of a refused order.
	MaxProxyProblem = 1 << 10
	// MaxProxyReason is the most bytes of the reason of a refused order.
	MaxProxyReason = 256
	// MaxProxyCommit is the most bytes of the ID of the commit that a workspace started with.
	MaxProxyCommit = 64
	// MaxProxyBranch is the most bytes of the branch that a workspace is on.
	MaxProxyBranch = 255
	// MaxProxyInput is the most bytes of the standard input of the main process, as the order for it has them.
	MaxProxyInput = 8 << 20
)

// ProxyMessage is one message of the workload proxy.
type ProxyMessage struct {
	Kind        ProxyMessageKind
	Certificate string
	Stream      GuestStream
	Data        []byte
	Code        *int
	Problem     string
}

// GuestContainers is what the supervisor's orders work on: the containers in the guest of one boot.
type GuestContainers interface {
	// Messages gives each message once, and closes once no more come.
	Messages() <-chan ProxyMessage
	// Hydrate puts the files of a repository into the workspace, before the first container.
	Hydrate(ctx context.Context, wanted GuestHydration) (WorkspaceStatus, error)
	Create(ctx context.Context, container GuestContainer) error
	Start(ctx context.Context) error
	// SendInput gives the main process data as its whole standard input, and then the end of it.
	SendInput(ctx context.Context, data []byte) error
	Signal(ctx context.Context, signal GuestSignal) error
	Health(ctx context.Context) (GuestHealth, error)
	// Patch gives the patch from the commit to the files of the workspace, and only a whole one.
	Patch(ctx context.Context, from string) ([]byte, error)
	// Save shuts the guest down, and says whether it saved the workspace.
	Save(ctx context.Context) (bool, error)
}

// HostNameServers takes the host's name servers, which the proxy asks for the guest's names.
type HostNameServers interface {
	SetServers(servers []netip.AddrPort)
}
