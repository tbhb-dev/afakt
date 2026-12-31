// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxyinherit is the workload proxy's side of what its supervisor hands it: the guest's connections, those
// to the server, the supervisor's, and on Windows what keeps its own memory out of error reports. The proxy links it, so it holds nothing
// of the supervisor's side, which is package proxyproc.
package proxyinherit
