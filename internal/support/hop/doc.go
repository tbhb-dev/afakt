// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hop authenticates the link between a workload's VM and its host.
//
// The guest is the TLS client and trusts only its workload's certificate. It
// then proves that it holds the workload's token, with an HMAC over keying
// material of this one TLS connection. The package opens nothing itself: both
// ends take a connection that the caller dialed or accepted.
package hop
