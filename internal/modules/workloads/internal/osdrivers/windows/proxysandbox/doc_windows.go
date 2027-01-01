// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxysandbox starts afakt-workload-proxy shut in on Windows: in a less privileged AppContainer of its own,
// with no right to start a process. The job object that limits it to one process is package proxyproc's.
package proxysandbox
