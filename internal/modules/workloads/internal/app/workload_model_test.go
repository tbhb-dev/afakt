// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

var errProfile = errors.New("not a profile")

// models takes the provider from in front of the colon.
type models struct{}

func (models) Provider(profile string) (string, error) {
	provider, _, found := strings.Cut(profile, ":")
	if !found {
		return "", errProfile
	}

	return provider, nil
}

// Only a profile of agy has its model proxy answer for a second host.
func TestModel(t *testing.T) {
	t.Parallel()

	for profile, hosts := range map[string][]string{
		"agy:mine": {egress.AgyOAuthHost}, "claude:mine": nil,
	} {
		provider, got, err := app.Model(models{}, profile)
		if err != nil || !strings.HasPrefix(profile, provider+":") || !slices.Equal(got, hosts) {
			t.Errorf("%s: %q, %q, %v", profile, provider, got, err)
		}
	}

	_, _, err := app.Model(models{}, "mine")
	if !errors.Is(err, errProfile) {
		t.Errorf("got %v", err)
	}
}

// The commands for local workloads get what Deps has for them.
func TestNewService(t *testing.T) {
	t.Parallel()

	service := app.NewService(app.Deps{Faults: noFaults{}}, errProfile)
	if service.Faults != (noFaults{}) || !errors.Is(service.Unavailable, errProfile) {
		t.Errorf("got %+v", service)
	}

	_, err := service.List(t.Context())
	if !errors.Is(err, errProfile) {
		t.Errorf("got %v", err)
	}
}
