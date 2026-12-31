// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmlink carries model requests from a workload's proxy to the server over
// HTTP/2. The proxy's end sends them over its link to the server. What the server takes
// of them is here too, on link.sock and behind any other route that has checked the caller.
package llmlink
