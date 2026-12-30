// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"time"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

// updaterJob is what a person calls the job.
const updaterJob = "updater"

// Schedule lets the system run the installed afaktup without anybody there.
type Schedule struct {
	Installation Installation
	Services     service.Driver
}

// Enable runs afaktup update now and at each interval. The job goes through the
// updater's link, so its definition stays the same through updates.
func (s Schedule) Enable(ctx context.Context, every time.Duration) (string, error) {
	note, err := s.Services.Enable(ctx, service.Job{
		Name:    updaterJob,
		Command: []string{s.Installation.command(release.Updater).target, "update"},
		Every:   every,
	})

	return note, errors.Join(err)
}

// Disable ends that. It succeeds without a job.
func (s Schedule) Disable(ctx context.Context) error {
	return errors.Join(s.Services.Disable(ctx, updaterJob))
}
