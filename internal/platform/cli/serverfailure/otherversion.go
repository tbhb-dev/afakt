// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverfailure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/errs"
	"go.tbhb.dev/afakt/sdk/go/system"
)

const (
	// versionLimit is how long the server has to say its version.
	versionLimit = 4 * time.Second
	// maxStatus is how long that answer can be, in bytes.
	maxStatus = 4 << 10
)

var (
	_ error = (*json.SyntaxError)(nil) // Tells errortype how encoding/json uses it.
	_ error = (*json.UnmarshalTypeError)(nil)
	_ error = (*time.ParseError)(nil)
)

// doubt marks the failure of a request that another version of the server can explain.
type doubt struct {
	coded  *errs.CodeError
	unread bool // The client can't read the answer.
}

func doubted(code, message string, unread bool) error {
	return &doubt{coded: &errs.CodeError{Code: code, Message: message}, unread: unread}
}

func (d *doubt) Error() string { return d.coded.Error() }
func (d *doubt) Unwrap() error { return d.coded }

// UnreadError reports an answer that the client can't read, under a code that says what
// became of the request.
func UnreadError(code, message string) error { return doubted(code, message, false) }

// Unreadable says whether err is from an answer that the client couldn't decode.
func Unreadable(err error) bool {
	_, syntax := errors.AsType[*json.SyntaxError](err)
	_, kind := errors.AsType[*json.UnmarshalTypeError](err)
	_, date := errors.AsType[*time.ParseError](err)

	return syntax || kind || date
}

// Restate gives a failure of a request another message. Its code stays, and so does
// whether another version of the server can explain it. A failure without a code stays
// as it is.
func Restate(failure error, message string) error {
	coded, ok := errors.AsType[*errs.CodeError](failure)
	if !ok {
		return failure
	}

	if marked, ok := errors.AsType[*doubt](failure); ok {
		return doubted(coded.Code, message, marked.unread)
	}

	return &causeError{error: cli.NewCodeError(coded.Code, message), cause: failure}
}

// Requester sends a request to the server. An *[go.tbhb.dev/afakt/sdk/go.Client] is one.
type Requester interface {
	URL() string
	Do(request *http.Request) (*http.Response, error)
}

// explained is a failure with what its command said about it, and the two versions.
type explained struct {
	coded   *errs.CodeError
	command string
}

func (e *explained) Error() string { return e.coded.Error() }
func (e *explained) Unwrap() error { return e.coded }

// Hint is the command that goes on from here.
func (e *explained) Hint() string { return e.command }

// ExplainVersion returns failure. If another version of the server can explain it, it asks
// the server for its version, and says both versions and what to do. Without a difference
// or a usable answer, failure stays as it is. own is the version of the client.
func ExplainVersion(ctx context.Context, server Requester, own string, failure error) error {
	marked, ok := errors.AsType[*doubt](failure)
	if !ok || own == "" {
		return failure
	}

	versions := otherVersion(ctx, server, own)
	if versions == "" {
		return failure
	}

	code, message, command := marked.coded.Code, marked.coded.Message, cli.Hint(failure)
	if marked.unread {
		code = "version-mismatch"
	}

	// A command stays at the end, so that a copy of it has nothing after it.
	if command != "" && strings.HasSuffix(message, command) {
		message = strings.TrimSuffix(versions, ".") + ". " + message
	} else {
		message = strings.TrimSuffix(message, ".") + ". " + versions
	}

	var out error = &explained{
		coded: &errs.CodeError{Code: code, Message: message}, command: command,
	}

	if read, ok := errors.AsType[*cli.ModeError](failure); ok {
		out = &cli.ModeError{Err: out, Mode: read.Mode}
	}

	if _, ok := errors.AsType[*cli.ToolError](failure); ok {
		out = &cli.ToolError{Err: out}
	}

	return out
}

// otherVersion asks the server for its version, and says how it differs from own. Without
// a difference or a usable answer, it returns "".
func otherVersion(ctx context.Context, server Requester, own string) string {
	ctx, cancel := context.WithTimeout(ctx, versionLimit)
	defer cancel()

	client, err := system.NewClient(server.URL(), system.WithHTTPClient(server))
	if err != nil {
		return ""
	}

	remote := strings.HasPrefix(server.URL(), "https://")
	read := client.GetStatus

	if remote {
		read = client.GetVersion
	}

	response, err := read(ctx)
	if err != nil {
		return ""
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(response.Body, maxStatus+1))
	if err != nil || len(raw) > maxStatus {
		return ""
	}

	return compare(own, response.StatusCode, raw, remote)
}

// compare is otherVersion for the answer of the server.
func compare(own string, status int, raw []byte, remote bool) string {
	var server struct {
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}

	// This accepts unknown fields, because a newer server can have more of them.
	err := json.Unmarshal(raw, &server)
	if err != nil || status != http.StatusOK || !remote && server.PID <= 0 ||
		server.Version == own {
		return ""
	}

	// Neither form can control the terminal.
	valid := semver.IsValid(server.Version)
	if !valid && server.Version != "dev" {
		return ""
	}

	order := 0 // Unknown, as for a dev build.
	if valid && semver.IsValid(own) {
		order = semver.Compare(server.Version, own)
	}

	return advice(own, server.Version, order, server.PID)
}

// advice says what to do about two versions. order is below 0 if the server is older, and
// 0 if nobody knows.
func advice(own, server string, order, pid int) string {
	if order > 0 {
		return fmt.Sprintf("This afakt (%s) is older than the running afakt server (%s). "+
			"Update it.", own, server)
	}

	which := ""
	if pid > 1 { // In a container, the server is process 1. Outside, that's the system.
		which = fmt.Sprintf(", which is process %d,", pid)
	}

	// Only the person knows the data folder, so DIR stands for it.
	restart := "Stop the server" + which +
		" and start it again: afakt-server-next --data-dir DIR"
	if order < 0 {
		return fmt.Sprintf("The running afakt server (%s) is older than this afakt (%s). %s",
			server, own, restart)
	}

	return fmt.Sprintf("The running afakt server (%s) and this afakt (%s) have different "+
		"versions. %s", server, own, restart)
}
