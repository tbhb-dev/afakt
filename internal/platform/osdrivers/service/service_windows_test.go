// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

func TestNew(t *testing.T) {
	t.Parallel()

	var driver service.Driver = service.New()

	_, err := driver.Enable(t.Context(), service.Job{Name: "it", Command: nil, Every: 0})
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without a service manager: %v", err)
	}
}
