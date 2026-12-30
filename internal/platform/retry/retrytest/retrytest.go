// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package retrytest shows a test which calls a package made through retry.
package retrytest

import (
	"testing"

	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"go.tbhb.dev/afakt/internal/platform/retry"
)

// NewTelemetry returns a Telemetry, and a function that names the spans that have ended.
func NewTelemetry(t *testing.T) (*retry.Telemetry, func() []string) {
	t.Helper()

	spans := tracetest.NewSpanRecorder()

	telemetry, err := retry.NewTelemetry(
		trace.NewTracerProvider(trace.WithSpanProcessor(spans)), nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	return telemetry, func() []string {
		ended := spans.Ended()
		names := make([]string, 0, len(ended))

		for _, span := range ended {
			names = append(names, span.Name())
		}

		return names
	}
}
