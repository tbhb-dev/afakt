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
// fmt exposes tokens in unexported fields, and slog's JSON handler exposes tokens nested
// in another struct. Keep tokens out of those structs when formatting or logging them.
type Token string

// String returns a redacted placeholder instead of the token.
func (Token) String() string { return redactedToken }

// GoString returns a redacted placeholder instead of the token.
func (Token) GoString() string { return "Token(" + redactedToken + ")" }

// Format writes a redacted placeholder for every format verb.
func (Token) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redactedToken) }

// LogValue returns a redacted log value instead of the token.
func (Token) LogValue() slog.Value { return slog.StringValue(redactedToken) }

// Credential is one credential issued to a workload supervisor for its own workload.
// Formatting or logging it never reveals Token.
type Credential struct {
	// Kind is the type of the secret, such as github-token. A supervisor skips credentials
	// with unfamiliar kinds and reports only the kind. It never reports the token.
	Kind string `json:"kind"`

	// Name The name of the credential in the server.
	Name string `json:"name"`

	// Token The credential's token value. Nobody writes it to a log or a disk, and printing or
	// logging the answer never shows it.
	Token Token `json:"token"`

	// Placeholder supplies a substitute for the main container's variables.
	Placeholder *IssuedPlaceholder `json:"placeholder,omitempty"` //exhaustruct:optional
}

// String formats the credential without revealing its token.
func (c Credential) String() string {
	return fmt.Sprintf("{Name:%s Kind:%s Token:%s}", c.Name, c.Kind, redactedToken)
}

// GoString formats the credential as Go syntax without revealing its token.
func (c Credential) GoString() string {
	return fmt.Sprintf(
		"workload.Credential{Kind:%q, Name:%q, Token:%s}",
		c.Kind,
		c.Name,
		redactedToken,
	)
}

// Format writes the credential without revealing its token for every format verb.
func (c Credential) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, c.GoString())

		return
	}

	_, _ = io.WriteString(state, c.String())
}

// LogValue returns a structured log value without the token.
func (c Credential) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("name", c.Name),
		slog.String("kind", c.Kind),
		slog.String("token", redactedToken),
	)
}

// CredentialList is a slice of credentials that redacts tokens when formatted or logged.
type CredentialList []Credential

// String formats the credential slice without revealing any token.
func (l CredentialList) String() string {
	parts := make([]string, len(l))
	for i, cred := range l {
		parts[i] = cred.String()
	}

	return "[" + strings.Join(parts, " ") + "]"
}

// GoString formats the credential slice as Go syntax without revealing any token.
func (l CredentialList) GoString() string {
	parts := make([]string, len(l))
	for i, cred := range l {
		parts[i] = cred.GoString()
	}

	return "workload.CredentialList{" + strings.Join(parts, ", ") + "}"
}

// Format writes the credential slice without revealing any token for every format verb.
func (l CredentialList) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, l.GoString())

		return
	}

	_, _ = io.WriteString(state, l.String())
}

// LogValue returns a structured log value without any token.
func (l CredentialList) LogValue() slog.Value {
	values := make([]slog.Value, len(l))
	for i, cred := range l {
		values[i] = cred.LogValue()
	}

	return slog.AnyValue(values)
}

// Credentials holds the credentials issued to a workload supervisor for its own workload.
// Formatting or logging it never reveals any token.
type Credentials struct {
	// Credentials The credentials for the workload. Empty when the workload has none.
	Credentials CredentialList `json:"credentials"`
}

// String formats the credential list without revealing any token.
func (c Credentials) String() string {
	return "{Credentials:" + c.Credentials.String() + "}"
}

// GoString formats the credential list as Go syntax without revealing any token.
func (c Credentials) GoString() string {
	return "workload.Credentials{Credentials:" + c.Credentials.GoString() + "}"
}

// Format writes the credential list without revealing any token for every format verb.
func (c Credentials) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, c.GoString())

		return
	}

	_, _ = io.WriteString(state, c.String())
}

// LogValue returns a structured log value without any token.
func (c Credentials) LogValue() slog.Value {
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

func formatCreds(creds *Credentials) string {
	if creds == nil {
		return "<nil>"
	}

	return creds.String()
}

func goFormatCreds(creds *Credentials) string {
	if creds == nil {
		return "nil"
	}

	return "&" + creds.GoString()
}
