// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

var errServices = errors.New("the service manager refused")

type services struct {
	service.Unsupported

	job      service.Job
	disabled string
}

func (s *services) Enable(_ context.Context, job service.Job) (string, error) {
	s.job = job

	return "a note", errServices
}

func (s *services) Disable(_ context.Context, name string) error {
	s.disabled = name

	return errServices
}

func TestSchedule(t *testing.T) {
	t.Parallel()

	var system services

	folders := programs.Folders{Root: "root", Commands: "bin"}
	schedule := installation.Schedule{
		Installation: installation.New(folders, programs.New()), Services: &system,
	}

	note, err := schedule.Enable(t.Context(), time.Minute)
	if note != "a note" || !errors.Is(err, errServices) {
		t.Errorf("enable: %q, %v", note, err)
	}

	want := service.Job{
		Name: "updater-next", Every: time.Minute,
		Command: []string{
			filepath.Join("root", "updater", programs.New().Executable("afaktup")), "update",
		},
	}
	if !reflect.DeepEqual(system.job, want) {
		t.Errorf("got the job %+v, want %+v", system.job, want)
	}

	err = schedule.Disable(t.Context())
	if system.disabled != "updater-next" || !errors.Is(err, errServices) {
		t.Errorf("disable %q: %v", system.disabled, err)
	}
}
