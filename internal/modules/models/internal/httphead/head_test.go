// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httphead_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"go.tbhb.dev/afakt/internal/modules/models/internal/httphead"
)

const (
	start = "POST /v1/messages?beta=true HTTP/1.1\r\n"
	host  = "Host: llm.example\r\n"
	post  = start + host
	// A head still to be closed.
	chunked = post + "Transfer-Encoding: chunked\r\n"
)

// read returns the head of raw and what follows it.
func read(raw string) (httphead.Head, string, error) {
	// The smallest buffer makes every long line come in parts.
	from := bufio.NewReaderSize(strings.NewReader(raw), 16)

	head, err := httphead.Read(from)
	if err != nil {
		return head, "", fmt.Errorf("head: %w", err)
	}

	rest, err := io.ReadAll(from)
	if err != nil {
		err = fmt.Errorf("rest: %w", err)
	}

	return head, string(rest), err
}

func TestKeepsLines(t *testing.T) {
	t.Parallel()

	lines := []string{
		"hOsT:llm.example", "x-b: \t two  words \t", "X-A: 1", "x-a: \xff", "content-LENGTH: 2",
	}

	head, rest, err := read(start + strings.Join(lines, "\r\n") + "\r\n\r\nhi")
	if err != nil {
		t.Fatal(err)
	}

	kept := make([]string, 0, len(head.Fields))
	for _, field := range head.Fields {
		kept = append(kept, field.Line)
	}

	if !slices.Equal(kept, lines) {
		t.Errorf("lines %q", kept)
	}

	got := []string{head.Method, head.Target, head.Host, head.Fields[1].Name, head.Fields[1].Value}
	want := []string{"POST", "/v1/messages?beta=true", "llm.example", "x-b", "two  words"}

	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	if head.Length != 2 || rest != "hi" {
		t.Errorf("length %d, then %q", head.Length, rest)
	}
}

func TestReadsLengths(t *testing.T) {
	t.Parallel()

	for fields, want := range map[string]int64{
		"":                               0,
		"Content-Length: 05\r\n":         5,
		"transfer-encoding: Chunked\r\n": httphead.Chunked,
	} {
		head, _, err := read(post + fields + "\r\n")
		if err != nil || head.Length != want {
			t.Errorf("%q: length %d: %v", fields, head.Length, err)
		}
	}
}

// ambiguous returns heads that two servers could read in different ways.
func ambiguous() map[string]string {
	return map[string]string{
		"empty first line":   "\r\n" + post + "\r\n",
		"bare LF":            post + "X: 1\n\r\n",
		"bare CR":            post + "X: 1\rContent-Length: 5\r\n\r\n",
		"folded":             post + "X: 1\r\n  2\r\n\r\n",
		"folded first":       start + " " + host + "\r\n",
		"space before colon": post + "Transfer-Encoding : chunked\r\n\r\n",
		"no colon":           post + "Content-Length 5\r\n\r\n",
		"name":               post + "X(1): 1\r\n\r\n",
		"NUL":                post + "X: a\x00b\r\n\r\n",
		"DEL":                post + "X: a\x7f\r\n\r\n",
		"two lengths":        post + "Content-Length: 5\r\nContent-Length: 6\r\n\r\n",
		"two equal lengths":  post + "Content-Length: 0\r\ncontent-length: 0\r\n\r\n",
		"list of lengths":    post + "Content-Length: 0, 0\r\n\r\n",
		"signed length":      post + "Content-Length: +0\r\n\r\n",
		"huge length":        post + "Content-Length: 9223372036854775808\r\n\r\n",
		"length and chunks":  post + "Content-Length: 5\r\nTransfer-Encoding: chunked\r\n\r\n",
		"two codings":        chunked + "Transfer-Encoding: chunked\r\n\r\n",
		"coding list":        post + "Transfer-Encoding: gzip, chunked\r\n\r\n",
		"other coding":       post + "Transfer-Encoding: identity\r\n\r\n",
		"Unicode coding":     post + "Transfer-Encoding: chun\u212aed\r\n\r\n",
		"trailer field":      post + "Trailer: Content-Length\r\n\r\n",
		"no host":            start + "\r\n",
		"two hosts":          post + host + "\r\n",
		"absolute target":    "GET http://llm.example/ HTTP/1.1\r\n" + host + "\r\n",
		"authority target":   "GET llm.example:443 HTTP/1.1\r\n" + host + "\r\n",
		"asterisk target":    "OPTIONS * HTTP/1.1\r\n" + host + "\r\n",
		"fragment":           "GET /a#b HTTP/1.1\r\n" + host + "\r\n",
		"broken escape":      "GET /%zz HTTP/1.1\r\n" + host + "\r\n",
		"raw byte in target": "GET /\xff HTTP/1.1\r\n" + host + "\r\n",
		"two spaces":         "GET  / HTTP/1.1\r\n" + host + "\r\n",
		"HTTP/1.0":           "GET / HTTP/1.0\r\n" + host + "\r\n",
		"method":             "G@T / HTTP/1.1\r\n" + host + "\r\n",
		"CONNECT":            "CONNECT / HTTP/1.1\r\n" + host + "\r\n",
	}
}

func TestRefuses(t *testing.T) {
	t.Parallel()

	cut := io.ErrUnexpectedEOF
	cases := map[string]struct {
		raw  string
		want error
	}{
		"nothing":  {"", io.EOF},
		"cut":      {post, cut},
		"cut line": {"POST / HT", cut},
	}

	for name, raw := range ambiguous() {
		cases[name] = struct {
			raw  string
			want error
		}{raw, httphead.ErrInvalid}
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := read(test.raw)
			if !errors.Is(err, test.want) {
				t.Errorf("got %v, want %v", err, test.want)
			}
		})
	}
}

func TestLimitsHead(t *testing.T) {
	t.Parallel()

	for extra, want := range map[int]error{0: nil, 1: httphead.ErrTooLarge} {
		fill := httphead.Limit - len(post+"X: \r\n\r\n") + extra

		_, _, err := read(post + "X: " + strings.Repeat("a", fill) + "\r\n\r\n")
		if !errors.Is(err, want) {
			t.Errorf("%d over the limit: %v", extra, err)
		}
	}
}

func TestKeepsReadError(t *testing.T) {
	t.Parallel()

	_, err := httphead.Read(bufio.NewReader(iotest.ErrReader(http.ErrHandlerTimeout)))
	if !errors.Is(err, http.ErrHandlerTimeout) {
		t.Error(err)
	}
}

// FuzzRead checks a safety property: whatever Read accepts, net/http reads the
// same way, up to the byte where its body starts.
func FuzzRead(f *testing.F) {
	f.Fuzz(func(t *testing.T, raw []byte) {
		ours := bufio.NewReader(bytes.NewReader(raw))

		head, err := httphead.Read(ours)
		if err != nil {
			return
		}

		theirs := bufio.NewReader(bytes.NewReader(raw))

		request, err := http.ReadRequest(theirs)
		if err != nil {
			t.Fatal("net/http refuses:", err)

			return
		}

		defer func() { _ = request.Body.Close() }()

		sameHead(t, head, request)

		rest, restErr := io.ReadAll(ours)
		after, afterErr := io.ReadAll(theirs)

		err = errors.Join(restErr, afterErr)
		if err != nil || !bytes.Equal(rest, after) {
			t.Fatalf("then %q, net/http %q: %v", rest, after, err)
		}
	})
}

func sameHead(t *testing.T, head httphead.Head, request *http.Request) {
	t.Helper()

	fields := http.Header{}
	for _, field := range head.Fields {
		fields.Add(field.Name, field.Value)
	}

	// net/http moves these two out of the header, and adds one for an old one.
	fields.Del("Host")
	fields.Del("Transfer-Encoding")

	if fields.Get("Pragma") == "no-cache" && fields["Cache-Control"] == nil {
		fields.Set("Cache-Control", "no-cache")
	}

	ours := []any{head.Method, head.Target, head.Host, head.Length}
	theirs := []any{request.Method, request.RequestURI, request.Host, request.ContentLength}

	if !slices.Equal(ours, theirs) {
		t.Fatalf("head %v, net/http %v", ours, theirs)
	}

	if !maps.EqualFunc(fields, request.Header, slices.Equal) {
		t.Fatalf("fields %q, net/http %q", fields, request.Header)
	}
}
