// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// The reasons that a removal gives.
const (
	// Unconfirmed is why a workload of a removed worker is lost: nobody knows
	// whether its virtual machine still runs.
	Unconfirmed = "unconfirmed"
	// NoWorkerFits is why a start that waited for a removed worker has failed.
	NoWorkerFits = "no-worker-fits"
)
