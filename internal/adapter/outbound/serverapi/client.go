// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverapi calls the API of the afakt server on this computer, through
// its Unix socket.
package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/sockets"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	shortLimit   = 10 * time.Second // For a request that waits for no person or vendor.
	prepareLimit = 2*time.Minute + 30*time.Second
	createLimit  = 3*time.Minute + 30*time.Second

	maxAnswer = 1 << 20
	maxList   = 16 << 20
)

// Client sends each request once, over a connection of its own.
type Client struct {
	version string // Of the program that runs, or "" to never compare it.
	socket  func() (string, error)
	uid     int // The user that the socket and the server have to belong to.
	peerUID func(fd uintptr) (int, error)
	open    func(context.Context) (net.Conn, error) // connect, except in a test.

	protocols *http.Protocols // Nil is HTTP/1.1.
}

// New returns a client for a program with this version. socket returns the path, or ""
// if there's none.
func New(version string, socket func() (string, error)) *Client {
	client := &Client{
		version: version,
		socket:  socket,
		uid:     os.Geteuid(),
		peerUID: sockets.Peer,
		open:    nil,

		protocols: nil,
	}
	client.open = client.connect

	return client
}

// call is one request, and the limits for its answer.
type call struct {
	method, path string
	body         []byte
	limit        time.Duration
	size         int64
	saves        bool // Without an answer, nobody knows whether the server saved it.
}

// unsure is what an error says when nobody knows what the server did.
func (c call) unsure() string {
	if c.saves {
		return " It may have saved your request."
	}

	return ""
}

// do sends a request and decodes its answer. No error quotes the request, or an
// answer that the client can't read.
func (c *Client) do(ctx context.Context, ask call, answer any) error {
	_, err := c.exchange(ctx, ask, "", answer)

	return err
}

// exchange is do for a request with an If-Match of match, unless that's empty. It also
// returns the answer's header.
func (c *Client) exchange(
	ctx context.Context, ask call, match string, answer any,
) (http.Header, error) {
	limited, cancel := context.WithTimeoutCause(ctx, ask.limit, coded("server-timeout",
		"The afakt server took too long to answer. Its log can say why."+ask.unsure()))
	defer cancel()

	status, header, raw, err := c.send(limited, ask, match)
	if err == nil {
		// The request's own limit can be nearly over by now.
		return header, c.decode(ctx, ask.path, status, raw, answer)
	}

	if limited.Err() != nil {
		return nil, context.Cause(limited) //nolint:wrapcheck // Ctrl+C has to stay an interruption.
	}

	return nil, err
}

func (c *Client) send(
	ctx context.Context, ask call, match string,
) (int, http.Header, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, ask.method, "http://afakt"+ask.path,
		bytes.NewReader(ask.body))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("make the request: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")

	if match != "" {
		request.Header.Set("If-Match", match)
	}

	conn, err := c.open(ctx)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = conn.Close() }()

	response, err := c.transport(conn).RoundTrip(request)
	if err == nil {
		defer func() { _ = response.Body.Close() }()

		raw, err := io.ReadAll(io.LimitReader(response.Body, ask.size))
		if err == nil {
			return response.StatusCode, response.Header, raw, nil
		}
	}

	return 0, nil, nil, stopped(" before it answered." + ask.unsure())
}

// transport sends one request on conn. Using it directly follows no redirect. It has no
// proxy, and repeats a request only on a connection that had an earlier one.
//
//nolint:forbidigo // The callers limit each request. A command shows the fault.
func (c *Client) transport(conn net.Conn) *http.Transport {
	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	return &http.Transport{
		Protocols:         c.protocols,
		DisableKeepAlives: true,
		DialContext:       func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	}
}

// connect opens a connection to a server that runs as the client's own user. A
// request can hold a secret, so nothing is sent to anyone else.
//
//nolint:forbidigo // do limits the dial as part of its request. A command shows the fault to the person.
func (c *Client) connect(ctx context.Context) (net.Conn, error) {
	path, err := c.socket()

	switch {
	case err != nil:
		return nil, fmt.Errorf("find the server's socket: %w", err)
	case path == "":
		return nil, unreachable(". The setting server.socket in the configuration names its socket")
	case !filepath.IsAbs(path):
		return nil, untrusted(path, "the path isn't absolute")
	}

	owner, err := files.SocketOwner(path)

	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return nil, fmt.Errorf("check the server's socket: %w", err)
	case errors.Is(err, os.ErrInvalid):
		return nil, untrusted(path, "it's a link or isn't a socket")
	case err != nil:
		return nil, unreachable("")
	case owner != c.uid:
		return nil, untrusted(path, "it belongs to another user")
	}

	conn, err := new(net.Dialer).DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, unreachable("")
	}

	// The file at the path can change after the check of its owner.
	if sockets.CheckPeer(conn, c.uid, c.peerUID) != nil {
		_ = conn.Close()

		return nil, untrusted(path, "the server there doesn't run as your user")
	}

	return conn, nil
}

// problem is an RFC 9457 problem document, as far as the client reads it.
type problem struct {
	Code, Detail string
	Errors       []struct{ Field string }
	// Workloads is what a refused removal of a worker adds.
	Workloads *serverv1.WorkerWorkloads
}

// decode reads the answer from path. An error is a problem document.
func (c *Client) decode(
	ctx context.Context, path string, status int, raw []byte, answer any,
) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))

	var refusal problem

	failed := status < http.StatusOK || status >= http.StatusMultipleChoices
	if failed {
		answer = &refusal
	} else {
		decoder.DisallowUnknownFields()
	}

	err := decoder.Decode(answer)
	if err == nil && !failed {
		err = translate(answer)
		if err != nil {
			return c.unknownValue(ctx, path, status, raw, err)
		}

		return nil
	}

	if err != nil || refusal.Code == "" {
		if versions := c.versions(ctx, path, "", status, raw); versions != "" {
			return coded("version-mismatch", versions)
		}

		return coded("server-error", fmt.Sprintf("The afakt server gave an answer with status %d "+
			"that this command can't read. The server's log can say why.", status))
	}

	return c.refused(ctx, path, status, raw, refusal)
}

// refused is the error of a problem document with a code.
func (c *Client) refused(
	ctx context.Context, path string, status int, raw []byte, problem problem,
) error {
	// A server's text must not control the terminal.
	words := strings.FieldsFunc(problem.Detail, unicode.IsControl)

	wrong := "" // The server names one field at most.
	if len(problem.Errors) > 0 {
		wrong = problem.Errors[0].Field
	}

	message := strings.Join(words, " ") + hint(problem.Code, wrong)

	if versions := c.versions(ctx, path, problem.Code, status, raw); versions != "" {
		message += ". " + versions
	}

	if path == reportsPath && status == http.StatusConflict && problem.Code == "NameInUse" {
		return worker.ErrNameInUse
	}

	failure := problemError(problem, message)
	if errors.Is(failure, serverv1.ErrValue) {
		return c.unknownValue(ctx, path, status, raw, failure)
	}

	return failure
}

// problemError is the error of a problem, with the workloads of a refused removal. The
// commands report and compare the word of its code, not the API's value.
func problemError(refusal problem, message string) error {
	code, err := serverv1.Word(refusal.Code)
	if err != nil {
		return errors.Join(err)
	}

	if refusal.Code != "WorkerHasWorkloads" || refusal.Workloads == nil {
		return coded(code, message)
	}

	err = heldWords(refusal.Workloads)
	if err != nil {
		return err
	}

	return fmt.Errorf("%w: %w", coded(code, message), hasWorkloads(*refusal.Workloads))
}

// unknownValue is the error of an answer with a value that this client can't read. It
// quotes the value, and says how the versions differ if they do.
func (c *Client) unknownValue(
	ctx context.Context, path string, status int, raw []byte, cause error,
) error {
	message := fmt.Sprintf("The afakt server's answer with status %d has a value that this "+
		"command doesn't know: %v.", status, cause)
	if versions := c.versions(ctx, path, "", status, raw); versions != "" {
		return coded("version-mismatch", message+" "+versions)
	}

	return coded("server-error", message+" The server's log can say why.")
}

// hint says what to do about an error of the server, if its own text doesn't.
func hint(code, field string) string {
	switch {
	case code == "ProfileNotFound", code == "IDPrefixMismatch":
		return ". Name a profile as PROVIDER:NAME, such as claude-code:primary, or by its ID"
	case code == "InvalidRequest" && field == "secretID":
		return ". Give one secret's whole ID, which starts with secret_"
	default:
		return ""
	}
}

func coded(code, message string) error { return &errs.CodeError{Code: code, Message: message} }

func stopped(how string) error {
	return coded("server-stopped", "The afakt server stopped"+how+
		" Start it in another terminal: afakt server start. Then run this command again.")
}

func unreachable(more string) error {
	return coded("server-unreachable", "No afakt server answers on this computer. "+
		"Start one in another terminal: afakt server start"+more)
}

func untrusted(path, reason string) error {
	return coded("server-not-trusted", fmt.Sprintf("afakt doesn't use the socket %q, because %s. "+
		"Check server.socket in the configuration.", path, reason))
}
