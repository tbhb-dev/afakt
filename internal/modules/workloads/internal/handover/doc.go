// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package handover is the contract between the supervisor of a workload and its afakt-workload-proxy, the process that
// the supervisor starts. The supervisor gives the proxy:
//
//   - two connections: one that each connection of the guest that the supervisor accepted comes over, before TLS,
//     until the guest has signed in, and one to the supervisor. Package proxyinherit says where the two are. On
//     Windows, they're pipes without a name, given once the proxy runs, which [Document.Inherited] names. And
//   - one [Document] in JSON on standard input, which [Document.Encode] writes.
//
// On its end of the socket pair, the supervisor then gives its orders and reads the proxy's messages, by the API of
// api/workloadproxy. It never reads what the guest sends. The proxy stays after the end of the guest's connection, and
// ends when the socket pair does.
//
// No secret is in an argument, a variable of the environment or a file.
package handover
