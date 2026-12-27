// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker

import (
	"log/slog"

	"go.temporal.io/sdk/client"

	sdklog "go.temporal.io/sdk/log"
)

// ClientOptions returns the options of a named worker's connection to Temporal.
// Without log, Temporal's library writes text to standard output.
func ClientOptions(log *slog.Logger, address, namespace string) client.Options {
	var opts client.Options

	opts.HostPort, opts.Namespace = address, namespace
	opts.Logger = sdklog.NewStructuredLogger(log)

	return opts
}
