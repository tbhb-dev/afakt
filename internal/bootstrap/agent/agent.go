// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agent connects the agent commands to the Bash parser and refusal log.
package agent

import "go.tbhb.dev/afakt/internal/adapter/outbound/shellguard"

// Guard supplies the command check and the workload's log writer.
func Guard() (func(list, text string) (string, error), func(line string)) {
	return shellguard.Refused, shellguard.Log
}
