// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkload"
)

type factory struct {
	serve   func(io.Writer) error
	status  func(error) int
	drivers map[string]func(context.Context, []string) error
}

func modules() factory {
	return factory{
		serve:   afaktworkload.Serve,
		status:  afaktworkload.Status,
		drivers: afaktworkload.DriverCommands(),
	}
}
