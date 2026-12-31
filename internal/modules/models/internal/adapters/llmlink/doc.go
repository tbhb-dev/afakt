// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmlink carries model requests from a workload's proxy to the server over
// HTTP/2 on the server's Unix socket. It has both ends. What the server takes of a
// model request on any other route is here too.
package llmlink
