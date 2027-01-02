// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"fmt"
	"io"
	"log/slog"
)

const secretMask = "[secret]"

// CertificateRequest is a certificate request in PEM. fmt and slog show [secret] for
// it, while JSON encoding keeps it, so that the server receives it.
type CertificateRequest string

// Format writes the mask for every verb of fmt.
func (CertificateRequest) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, secretMask)
}

// String returns the mask.
func (CertificateRequest) String() string { return secretMask }

// GoString returns the mask.
func (CertificateRequest) GoString() string { return secretMask }

// LogValue returns the mask for slog.
func (CertificateRequest) LogValue() slog.Value { return slog.StringValue(secretMask) }

// LogValue returns what a log may have of the request. Without it, slog's JSON
// handler would encode the certificate request.
func (r TokenRequest) LogValue() slog.Value {
	var audiences []Audience
	if r.Audiences != nil {
		audiences = *r.Audiences
	}

	return slog.GroupValue(
		slog.Any("audiences", audiences),
		slog.Bool("certificateRequest", r.CertificateRequest != nil),
	)
}

// LogValue returns the token's audience and lifetime, without the token.
func (t IssuedToken) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("audience", string(t.Audience)),
		slog.Int("expiresInSeconds", t.ExpiresInSeconds),
		slog.String("token", secretMask),
	)
}

// LogValue returns what a log may have of the answer, without any token.
func (a TokenAnswer) LogValue() slog.Value {
	tokens := make([]slog.Value, len(a.Tokens))
	for i, token := range a.Tokens {
		tokens[i] = token.LogValue()
	}

	return slog.GroupValue(
		slog.Any("tokens", tokens),
		slog.Bool("certificate", a.Certificate != nil),
	)
}

// The response of the client also holds the raw body, which has the tokens.

// String formats the response without its body.
func (r IssueWorkloadTokensResponse) String() string {
	return fmt.Sprintf("{Status:%s Body:%s}", r.Status(), secretMask)
}

// GoString formats the response as Go syntax without its body.
func (r IssueWorkloadTokensResponse) GoString() string {
	return fmt.Sprintf(
		"workload.IssueWorkloadTokensResponse{Status:%q, Body:%s}", r.Status(), secretMask,
	)
}

// Format writes the response without its body for every verb of fmt.
func (r IssueWorkloadTokensResponse) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, r.GoString())

		return
	}

	_, _ = io.WriteString(state, r.String())
}

// LogValue returns the response without its body.
func (r IssueWorkloadTokensResponse) LogValue() slog.Value {
	return slog.GroupValue(slog.String("status", r.Status()), slog.String("body", secretMask))
}
