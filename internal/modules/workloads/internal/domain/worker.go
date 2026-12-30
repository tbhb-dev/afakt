// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// PollQueue is the Temporal task queue that the worker with this ID takes its
// workloads from. Its poller there has the worker's ID as its identity.
func PollQueue(id string) string { return "workloads/" + id }
