// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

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
