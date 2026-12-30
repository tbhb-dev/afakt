// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// Keep this first report as a fixture when the server updates before its workers.
func TestWorkerReport(t *testing.T) {
	t.Parallel()

	const (
		ready  = `{"type":"Ready","status":"True","reason":""}`
		report = `{"id":"worker_01kc000000e008000000000001","name":"studio","run":3,"sequence":17,"version":"v0.1.0",
			"labels":{"os":"macos","architecture":"arm64","hypervisor":"vz"},
			"capacity":{"cpus":12,"memory":"64GiB","workloads":1},
			"allocatable":{"cpus":12,"memory":"56GiB","workloads":1},
			"workloadOverhead":{"memory":"512MiB"},"conditions":[` + ready + `]}`
	)

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	for _, body := range []string{report, strings.Replace(report, ready,
		`{"type":"Ready","status":"False","reason":"NoHypervisor"}`, 1)} {
		_, err = wirecheck.Decode[serverv1.WorkerReport](checker, "WorkerReport", []byte(body))
		requireOK(t, err)
	}

	_, err = wirecheck.Decode[serverv1.WorkerReportAnswer](
		checker,
		"WorkerReportAnswer",
		[]byte("{}"),
	)
	requireOK(t, err)

	for _, change := range [][2]string{
		{ready, ""},
		{ready, ready + "," + ready},
		{readyValue, "Other"},
		{"True", "Unknown"},
		{`"True"`, "true"},
		{`"True"`, `"true"`}, // The old spelling.
		{`"hypervisor"`, `"other":"x","hypervisor"`},
		{`"sequence":17,`, ""},
		{`"workloadOverhead":{"memory":"512MiB"},`, ""},
		{"512MiB", "-1GiB"},
		{"studio", "1bad"},
	} {
		body := strings.Replace(report, change[0], change[1], 1)

		_, err = wirecheck.Decode[serverv1.WorkerReport](checker, "WorkerReport", []byte(body))
		if err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}
