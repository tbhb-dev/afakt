// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/af"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// check runs the check of a caller on a request of a connection with this
// certificate, or none, and returns the ID or the status and the code.
func check(t *testing.T, handler *af.Handler, certificate *tls.Certificate) string {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	request.Pattern, request.TLS = whoami, new(tls.ConnectionState)

	if certificate != nil {
		request.TLS.PeerCertificates = []*x509.Certificate{certificate.Leaf}
	}

	caller, err := handler.Caller(request)
	if problem, ok := errors.AsType[*problemdetails.Error](err); ok {
		return strconv.Itoa(problem.Status) + " " + problem.Code
	}

	return caller.ID
}

// Only a listed certificate with the key of a current sign-in passes. Each refusal
// has a record, and one of a certificate that isn't listed also has a warning.
func TestCaller(t *testing.T) {
	t.Parallel()

	server, handler := newStand(t)
	earlier := server.issue(idA)
	later := server.issue(idA) // With another key.
	forged, worker := server.ca.AF(t, idA), server.ca.Worker(t, "worker_01")

	for _, row := range []struct {
		certificate  *tls.Certificate
		answer, rule string
	}{
		{later, idA, ""},
		{earlier, notSignedIn, af.RuleNotSignedIn},
		{forged, notSignedIn, af.RuleNotIssued},
		{nil, notSignedIn, "missing-certificate"},
		{worker, notSignedIn, "subject"},
	} {
		before := len(server.records())
		answer := check(t, handler, row.certificate)
		records := server.records()[before:]
		rule := ""

		if len(records) == 1 {
			rule = records[0].Rule

			if records[0].Route != whoami || records[0].Address != "192.0.2.1" {
				t.Errorf("the record %+v", records[0])
			}
		}

		if answer != row.answer || rule != row.rule {
			t.Errorf("%q with the rule %q, want %+v", answer, rule, row)
		}
	}

	unlisted := server.records()[1]
	if unlisted.AFID != idA || unlisted.Serial != forged.Leaf.SerialNumber.Text(16) ||
		!strings.Contains(server.logs.String(), "doesn't list") {
		t.Errorf("record %+v, logs %s", unlisted, server.logs)
	}
}

// A failure of the server neither counts as signed in, nor asks to sign in again.
func TestCallerFailures(t *testing.T) {
	t.Parallel()

	server, handler := newStand(t)
	certificate := server.issue(idA)
	server.database = errBroken

	if answer := check(t, handler, certificate); answer != noDatabase {
		t.Errorf("without a database: %s", answer)
	}

	server.database, server.noRecords = nil, errBroken

	if answer := check(t, handler, nil); answer != "503 AuditUnavailable" {
		t.Errorf("without a record: %s", answer)
	}
}
