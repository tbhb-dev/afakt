// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"regexp"
)

var workerName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// ValidWorkerName reports whether name matches the worker name syntax.
func ValidWorkerName(name string) bool { return workerName.MatchString(name) }
