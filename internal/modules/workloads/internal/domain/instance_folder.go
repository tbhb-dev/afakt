// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// EndedAnswer is the answer of a server that has taken the end of an instance, and
// RemovedAnswer that of one that has removed the worker, whose machines then end.
const (
	EndedAnswer   = "ended"
	RemovedAnswer = "worker-removed"
)
