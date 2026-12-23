// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmgateway owns how a model request reaches its provider and how the
// answer comes back.
package llmgateway

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
)

const (
	// heldLimit is the largest compressed answer that's held to be checked.
	heldLimit = 8 << 20
	readSize  = 32 << 10
	// compressionOff is the setting that keeps a harness from asking for it.
	compressionOff = "set CLAUDE_CODE_DISABLE_RESPONSE_COMPRESSION=1"
)

// EchoCheck keeps a credential out of the answers to model requests.
type EchoCheck struct {
	log     *slog.Logger
	secrets [][]byte
	longest int
}

// NewEchoCheck returns a check for every form in which an answer could carry the
// credential.
func NewEchoCheck(log *slog.Logger, secrets ...string) *EchoCheck {
	check := &EchoCheck{log: log, secrets: make([][]byte, 0, len(secrets)), longest: 0}
	for _, secret := range secrets {
		check.secrets = append(check.secrets, []byte(secret))
		check.longest = max(check.longest, len(secret))
	}

	return check
}

// Relay sends the provider's status, headers and body to writer, and none of them
// that hold the credential. The caller first removes the headers that it won't
// pass on, and closes the body. Trailers are dropped.
//
// An answer that's refused before its headers are sent becomes a 502. After
// that, Relay cuts the answer by panicking with [http.ErrAbortHandler], so that
// a part of it can't pass for the whole.
func (c *EchoCheck) Relay(ctx context.Context, writer http.ResponseWriter, resp *http.Response) {
	for _, values := range resp.Header {
		for _, value := range values {
			if c.found([]byte(value)) {
				c.refuseEcho(ctx, writer, "header")

				return
			}
		}
	}

	encoding := strings.ToLower(strings.Join(resp.Header.Values("Content-Encoding"), ","))
	mediaType, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")

	switch {
	case encoding == "" || encoding == "identity":
		c.stream(ctx, writer, resp)
	case strings.EqualFold(strings.TrimSpace(mediaType), "text/event-stream"):
		c.refuse(ctx, writer, "compressed-stream",
			"a compressed stream can't be checked as it arrives: "+compressionOff)
	default:
		c.hold(ctx, writer, resp, encoding)
	}
}

// stream sends an uncompressed body as it arrives. It holds back only an end
// that could be the start of the credential, until the next read decides it.
func (c *EchoCheck) stream(ctx context.Context, writer http.ResponseWriter, resp *http.Response) {
	out := http.NewResponseController(writer)
	sendHead(writer, resp)
	abortOn(out.Flush())

	buf := make([]byte, c.longest+readSize)
	held := 0

	for {
		n, err := resp.Body.Read(buf[held:])
		data := buf[:held+n]

		if c.found(data) {
			c.warn(ctx, credentialEcho, "body")
			panic(http.ErrAbortHandler)
		}

		keep := 0
		if err != io.EOF {
			keep = c.partial(data)
		}

		if send := data[:len(data)-keep]; len(send) > 0 {
			_, writeErr := writer.Write(send)
			abortOn(writeErr)
			abortOn(out.Flush())
		}

		if err == io.EOF {
			return
		}

		abortOn(err)

		held = copy(buf, data[len(data)-keep:])
	}
}

// hold reads a compressed body whole, and sends it unchanged after what it
// decodes to has been checked.
func (c *EchoCheck) hold(
	ctx context.Context,
	writer http.ResponseWriter,
	resp *http.Response,
	encoding string,
) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, heldLimit+1))
	if err != nil || len(body) > heldLimit || encoding != "gzip" {
		c.refuseUnscannable(ctx, writer)

		return
	}

	found, whole := false, false

	decoded, err := gzip.NewReader(bytes.NewReader(body))
	if err == nil {
		found, whole = c.scan(decoded)
	}

	switch {
	case found:
		c.refuseEcho(ctx, writer, "body")
	case !whole:
		c.refuseUnscannable(ctx, writer)
	default:
		sendHead(writer, resp)
		_, writeErr := writer.Write(body)
		abortOn(writeErr)
	}
}

// scan looks for the credential in all of r without keeping what it has read.
// It reports whether it found it, and whether r was read to its end.
func (c *EchoCheck) scan(r io.Reader) (bool, bool) {
	buf := make([]byte, c.longest+readSize)
	held := 0

	for {
		n, err := r.Read(buf[held:])
		data := buf[:held+n]

		if c.found(data) {
			return true, false
		}

		if err != nil {
			return false, err == io.EOF
		}

		held = copy(buf, data[len(data)-c.partial(data):])
	}
}

func (c *EchoCheck) found(data []byte) bool {
	return slices.ContainsFunc(c.secrets, func(secret []byte) bool {
		return bytes.Contains(data, secret)
	})
}

// partial is the length of the longest end of data that starts a secret without
// completing it.
func (c *EchoCheck) partial(data []byte) int {
	longest := 0

	for _, secret := range c.secrets {
		for n := min(len(secret)-1, len(data)); n > longest; n-- {
			if bytes.HasSuffix(data, secret[:n]) {
				longest = n
			}
		}
	}

	return longest
}

func (c *EchoCheck) warn(ctx context.Context, reason, place string) {
	c.log.WarnContext(ctx, "model answer stopped", "reason", reason, "place", place)
}

func (c *EchoCheck) refuseEcho(ctx context.Context, writer http.ResponseWriter, place string) {
	c.warn(ctx, credentialEcho, place)
	refusal(http.StatusBadGateway, credentialEcho, "the answer held the credential", nil).
		Write(writer)
}

func (c *EchoCheck) refuseUnscannable(ctx context.Context, writer http.ResponseWriter) {
	const message = "the provider's compressed answer couldn't be checked: " + compressionOff

	c.refuse(ctx, writer, "response-unscannable", message)
}

func (c *EchoCheck) refuse(ctx context.Context, writer http.ResponseWriter, reason, text string) {
	c.warn(ctx, reason, "body")
	refusal(http.StatusBadGateway, reason, text, nil).Write(writer)
}

func sendHead(writer http.ResponseWriter, resp *http.Response) {
	maps.Copy(writer.Header(), resp.Header)

	writer.WriteHeader(resp.StatusCode)
}

// abortOn cuts an answer that can't be completed.
func abortOn(err error) {
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
