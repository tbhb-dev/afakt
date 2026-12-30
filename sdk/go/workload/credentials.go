// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

const redactedToken = "[redacted]"

// Token holds a credential's token value and redacts it from formatting and logging.
// Nobody writes a token to a log or a disk.
type Token string

// String returns a redacted placeholder instead of the token.
func (Token) String() string { return redactedToken }

// GoString returns a redacted placeholder instead of the token.
func (Token) GoString() string { return "Token(" + redactedToken + ")" }

// Format writes a redacted placeholder for every format verb.
func (Token) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redactedToken) }

// LogValue returns a redacted log value instead of the token.
func (Token) LogValue() slog.Value { return slog.StringValue(redactedToken) }

// WorkloadCredentialKind defines the secret type of a workload credential.
// Secret type names stay as RFC 0020 spells them.
//
//nolint:revive // Matches the OpenAPI schema name in api/workload/v1.
type WorkloadCredentialKind string

// Defines values for WorkloadCredentialKind.
const (
	WorkloadCredentialKindGithubToken WorkloadCredentialKind = "github-token"
)

// Valid reports whether the value is a known member of the WorkloadCredentialKind enum.
func (e WorkloadCredentialKind) Valid() bool {
	return e == WorkloadCredentialKindGithubToken
}

// WorkloadCredential is one credential issued to a workload supervisor for its own workload.
// Formatting or logging it never reveals Token.
//
//nolint:revive // Matches the OpenAPI schema name in api/workload/v1.
type WorkloadCredential struct {
	// Kind The secret type of the credential. Names of secret types stay as RFC 0020 spells them.
	Kind WorkloadCredentialKind `json:"kind"`

	// Name The name of the credential in the server.
	Name string `json:"name"`

	// Token The credential's token value. Nobody writes it to a log or a disk, and printing or
	// logging the answer never shows it.
	Token Token `json:"token"`
}

// String formats the credential without revealing its token.
func (c WorkloadCredential) String() string {
	return fmt.Sprintf("{Name:%s Kind:%s Token:%s}", c.Name, c.Kind, redactedToken)
}

// GoString formats the credential as Go syntax without revealing its token.
func (c WorkloadCredential) GoString() string {
	return fmt.Sprintf(
		"workload.WorkloadCredential{Kind:%q, Name:%q, Token:%s}",
		c.Kind,
		c.Name,
		redactedToken,
	)
}

// Format writes the credential without revealing its token for every format verb.
func (c WorkloadCredential) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, c.GoString())

		return
	}

	_, _ = io.WriteString(state, c.String())
}

// LogValue returns a structured log value without the token.
func (c WorkloadCredential) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("name", c.Name),
		slog.String("kind", string(c.Kind)),
		slog.String("token", redactedToken),
	)
}

// WorkloadCredentialList is a slice of credentials that redacts tokens when formatted or logged.
//
//nolint:revive // Matches the OpenAPI schema name in api/workload/v1.
type WorkloadCredentialList []WorkloadCredential

// String formats the credential slice without revealing any token.
func (l WorkloadCredentialList) String() string {
	parts := make([]string, len(l))
	for i, cred := range l {
		parts[i] = cred.String()
	}

	return "[" + strings.Join(parts, " ") + "]"
}

// GoString formats the credential slice as Go syntax without revealing any token.
func (l WorkloadCredentialList) GoString() string {
	parts := make([]string, len(l))
	for i, cred := range l {
		parts[i] = cred.GoString()
	}

	return "workload.WorkloadCredentialList{" + strings.Join(parts, ", ") + "}"
}

// Format writes the credential slice without revealing any token for every format verb.
func (l WorkloadCredentialList) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, l.GoString())

		return
	}

	_, _ = io.WriteString(state, l.String())
}

// LogValue returns a structured log value without any token.
func (l WorkloadCredentialList) LogValue() slog.Value {
	values := make([]slog.Value, len(l))
	for i, cred := range l {
		values[i] = cred.LogValue()
	}

	return slog.AnyValue(values)
}

// WorkloadCredentials is the credentials issued to a workload supervisor for its own workload.
// Formatting or logging it never reveals any token.
//
//nolint:revive // Matches the OpenAPI schema name in api/workload/v1.
type WorkloadCredentials struct {
	// Credentials The credentials for the workload. Empty when the workload has none.
	Credentials WorkloadCredentialList `json:"credentials"`
}

// String formats the credential list without revealing any token.
func (c WorkloadCredentials) String() string {
	return "{Credentials:" + c.Credentials.String() + "}"
}

// GoString formats the credential list as Go syntax without revealing any token.
func (c WorkloadCredentials) GoString() string {
	return "workload.WorkloadCredentials{Credentials:" + c.Credentials.GoString() + "}"
}

// Format writes the credential list without revealing any token for every format verb.
func (c WorkloadCredentials) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, c.GoString())

		return
	}

	_, _ = io.WriteString(state, c.String())
}

// LogValue returns a structured log value without any token.
func (c WorkloadCredentials) LogValue() slog.Value {
	return slog.GroupValue(slog.Any("credentials", c.Credentials.LogValue()))
}

// String formats the response without revealing the raw body or any token.
func (r GetStartCredentialsResponse) String() string {
	return fmt.Sprintf(
		"{Status:%s Body:%s JSON200:%s}",
		r.Status(),
		redactedToken,
		formatCreds(r.JSON200),
	)
}

// GoString formats the response as Go syntax without revealing the raw body or any token.
func (r GetStartCredentialsResponse) GoString() string {
	return fmt.Sprintf(
		"workload.GetStartCredentialsResponse{Status:%q, Body:%s, JSON200:%s}",
		r.Status(),
		redactedToken,
		goFormatCreds(r.JSON200),
	)
}

// Format writes the response without revealing the raw body or any token for every format verb.
func (r GetStartCredentialsResponse) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, r.GoString())

		return
	}

	_, _ = io.WriteString(state, r.String())
}

// LogValue returns a structured log value without the raw body or any token.
func (r GetStartCredentialsResponse) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("status", r.Status()),
		slog.String("body", redactedToken),
	}
	if r.JSON200 != nil {
		attrs = append(attrs, slog.Any("credentials", r.JSON200.LogValue()))
	}

	return slog.GroupValue(attrs...)
}

func formatCreds(creds *WorkloadCredentials) string {
	if creds == nil {
		return "<nil>"
	}

	return creds.String()
}

func goFormatCreds(creds *WorkloadCredentials) string {
	if creds == nil {
		return "nil"
	}

	return "&" + creds.GoString()
}
