// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package handover is the contract between the supervisor of a workload and its afakt-workload-proxy, the process that
// the supervisor starts. The supervisor gives the proxy:
//
//   - a socket on the descriptor [GuestsDescriptor], which each connection of the guest that it accepted comes over,
//     before TLS, until the guest has signed in,
//   - one end of a socket pair on the descriptor [ControlDescriptor], and
//   - one [Document] and then its [Values] in JSON on standard input, which [Document.Encode] and [Values.Encode]
//     write.
//
// The order counts. The proxy reads the document, shuts itself in, and writes [Ready] on its standard output. Only
// then does the supervisor ask the server for the values, and only once the proxy has them does the virtual machine
// boot. A proxy that can't shut itself in ends instead, and no machine boots.
//
// On its end of the socket pair, the supervisor then gives its orders and reads the proxy's messages, by the API of
// api/workloadproxy. It never reads what the guest sends. The proxy stays after the end of the guest's connection, and
// ends when the socket pair does.
//
// No secret is in an argument, a variable of the environment or a file.
package handover
