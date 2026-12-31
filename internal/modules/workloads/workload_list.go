// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"errors"
	"time"
)

// WorkloadListLimit is the default page size, and MaxWorkloadListLimit bounds a request.
const (
	WorkloadListLimit    = 30
	MaxWorkloadListLimit = 100
)

// ErrInvalidWorkloadPage means the page size or continuation ID is invalid.
var ErrInvalidWorkloadPage = errors.New("the workload list limit or continuation ID is invalid")

// WorkloadSummary contains the information needed to find a workload.
type WorkloadSummary struct {
	ID, Image string
	Phase     WorkloadPhase
	CreatedAt time.Time
}

// WorkloadPhase describes the main process for a person looking at a workload list.
type WorkloadPhase string

// Phases shown in workload summaries.
const (
	PhaseWaiting  WorkloadPhase = "Waiting"
	PhaseActive   WorkloadPhase = "Active"
	PhaseFinished WorkloadPhase = "Finished"
)

// WorkloadPage is a bounded list. NextAfter is empty on the last page.
type WorkloadPage struct {
	Workloads []WorkloadSummary
	Total     int
	NextAfter string
}
