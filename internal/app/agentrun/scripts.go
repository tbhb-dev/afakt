// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentrun contains the scripts for running a coding agent in a workload.
package agentrun

import _ "embed"

//go:embed start.sh
var startScript string

//go:embed run.sh
var runScript string

//go:embed poll.sh
var pollScript string

//go:embed stop.sh
var stopScript string
