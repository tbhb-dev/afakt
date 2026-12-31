// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package handover is the contract between the supervisor of a workload and its afakt-workload-proxy, the process that
// the supervisor starts. The supervisor gives the proxy:
//
//   - the guest's accepted connection, before TLS, on the descriptor [GuestDescriptor],
//   - one end of a socket pair on the descriptor [ControlDescriptor], or on Windows the guest's socket and a pipe
//     without a name, both given once the proxy runs, which [Document.Inherited] names, and
//   - one [Document] in JSON on standard input, which [Document.Encode] writes.
//
// The proxy writes one [Ready] line on standard output when it's ready. The supervisor then calls the guest on its end
// of the socket pair, with the client of guestclient.ConnectPlain. The proxy ends when the guest's connection or the
// socket pair ends.
//
// No secret is in an argument, a variable of the environment or a file.
package handover
