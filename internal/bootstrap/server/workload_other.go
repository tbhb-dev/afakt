// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package server

import (
	"context"

	"go.tbhb.dev/afakt/internal/workflow/activities"
)

func configureWorkloads(context.Context, *activities.Workloads) error { return nil }
