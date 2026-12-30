// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/models"
)

const (
	lowerCase  = "x-B: 2"
	cookie     = "a=b"
	cookieLine = "Set-Cookie: " + cookie + "\r\n"
)

// field returns a header line of a request from "Name: value".
func field(line string) models.HeaderField {
	name, value, _ := strings.Cut(line, ": ")

	return models.HeaderField{Name: name, Value: value}
}

// readRaw returns the next request with all its bytes. It reads the head to its empty line,
// and a body as long as the head says, so a request that lacks a line ends the read.
func readRaw(reader *bufio.Reader) string {
	var raw strings.Builder

	length := 0

	for {
		line, err := reader.ReadString('\n')
		raw.WriteString(line)

		if err != nil {
			return raw.String()
		}

		if line == "\r\n" {
			break
		}

		name, value, found := strings.Cut(line, ":")
		if found && strings.EqualFold(name, "Content-Length") {
			length, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}

	body := make([]byte, length)
	read, _ := io.ReadFull(reader, body)
	raw.Write(body[:read])

	return raw.String()
}

// What the provider reads is what the harness wrote, byte for byte: the order and case of
// its lines, the escapes of its path, and its Accept-Encoding. Only the Host line names
// the provider in place of afakt's own name.
func TestRequestShapes(t *testing.T) {
	t.Parallel()

	const host = "Host: llm.afakt.internal"

	for name, test := range map[string]struct {
		method, target, body string
		lines                []string
	}{
		"encodings": {
			http.MethodPost, "/v1/messages?beta=true", "{}",
			[]string{lowerCase, host, "Accept-Encoding: gzip, br, zstd", "X-a: 1", "Content-Length: 2"},
		},
		"head": {http.MethodHead, "/", "", []string{lowerCase, host, "X-a: 1"}},
		"escaped get": {
			http.MethodGet, "//v1/any%2Froute?x=1", "",
			[]string{host, "Authorization: Bearer secret", "Accept-Encoding: gzip"},
		},
		"delete with a body": {
			http.MethodDelete, "/v1/files/a", "{}",
			[]string{lowerCase, host, "X-Api-Key: their-own", "content-length: 2"},
		},
	} {
		var sent strings.Builder

		sent.WriteString(test.method + " " + test.target + " HTTP/1.1\r\n")

		request := models.ModelRequest{
			Method: test.method,
			Target: test.target,
			Header: nil,
			Body:   []byte(test.body),
		}
		for _, line := range test.lines {
			request.Header = append(request.Header, field(line))

			sent.WriteString(
				strings.Replace(line, "llm.afakt.internal", "api.anthropic.com", 1) + "\r\n",
			)
		}

		want := sent.String() + "\r\n" + test.body
		client := provider(t, func(conn net.Conn, reader *bufio.Reader) {
			got := readRaw(reader)
			if got != want {
				t.Errorf("%s: the provider got\n%q\nwant\n%q", name, got, want)
			}

			_, _ = io.WriteString(conn, whole)
		})

		_, _, err := fetch(t.Context(), client, scope(), request)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What the provider answers reaches the caller whole: the status, each value of a header
// in its order, and the body, or no body to a HEAD request, whatever its length says.
func TestAnswerShapes(t *testing.T) {
	t.Parallel()

	const length = "Content-Length: 0\r\n\r\n"

	for name, test := range map[string]struct {
		method, reply, body string
		status              int
		header              map[string][]string
	}{
		"unauthorized": {
			http.MethodPost, "401 Unauthorized\r\nContent-Length: 6\r\n" + cookieLine + "\r\ntheirs", "theirs",
			401,
			map[string][]string{"Set-Cookie": {cookie}},
		},
		"head": {
			http.MethodHead, "404 Not Found\r\nContent-Length: 9\r\nx-two: 2\r\nX-ONE: 1\r\n\r\n", "",
			404,
			map[string][]string{"X-Two": {"2"}, "X-One": {"1"}},
		},
		"redirect": {
			http.MethodGet, "307 Temporary Redirect\r\nLocation: https://elsewhere.test/\r\n" + length, "",
			307,
			map[string][]string{"Location": {"https://elsewhere.test/"}},
		},
		"cookies in order": {
			http.MethodDelete,
			"204 No Content\r\nSet-Cookie: c=d\r\n" + cookieLine + "Afakt-Any: 1\r\n\r\n", "",
			204,
			map[string][]string{"Set-Cookie": {"c=d", cookie}, "Afakt-Any": {"1"}},
		},
	} {
		client, dials := countedProvider(t, answer("HTTP/1.1 "+test.reply))
		request := model()
		request.Method = test.method

		response, body, err := fetch(t.Context(), client, scope(), request)
		if err != nil || response.Status != test.status || body != test.body {
			t.Errorf("%s: %d %q, %v", name, response.Status, body, err)
		}

		// A client that followed the redirect would open a second connection.
		if got := dials.Load(); got != 1 {
			t.Errorf("%s: %d connections, want 1", name, got)
		}

		for key, values := range test.header {
			if got := http.Header(response.Header).Values(key); !slices.Equal(got, values) {
				t.Errorf("%s: %s is %q, want %q", name, key, got, values)
			}
		}
	}
}

// encoded has "one " and "two" for each coding, as a compressor flushes them.
func encoded() map[string][2]string {
	return map[string][2]string{
		"": {"one ", "two"},
		"gzip": {
			"\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\xca\xcfKU\x00\x00\x00\x00\xff\xff",
			"+)\xcf\x07\x00/\x89\x07\xcd\x07\x00\x00\x00",
		},
		"br":   {"\x8b\x01\x80one ", "\x10\x00\x08two\x03"},
		"zstd": {"\x28\xb5\x2f\xfd\x00X\x20\x00\x00one ", "\x19\x00\x00two"},
	}
}

// compress answers one request with the parts of coding. The second one only goes out
// once next is closed. Without next, both go out at once, with their length.
func compress(t *testing.T, coding string, parts [2]string, next <-chan struct{}) play {
	t.Helper()

	return func(conn net.Conn, reader *bufio.Reader) {
		request, err := http.ReadRequest(reader)
		if err != nil {
			return
		}

		if got := request.Header.Get("Accept-Encoding"); got != coding {
			t.Errorf("%q: the provider got Accept-Encoding %q", coding, got)
		}

		head := okLine
		if coding != "" {
			head += "Content-Encoding: " + coding + "\r\n"
		}

		if next == nil {
			_, _ = fmt.Fprintf(conn, "%sContent-Length: %d\r\n\r\n%s%s",
				head, len(parts[0])+len(parts[1]), parts[0], parts[1])

			return
		}

		_, _ = fmt.Fprintf(conn, "%sTransfer-Encoding: chunked\r\n\r\n%x\r\n%s\r\n",
			head, len(parts[0]), parts[0])

		<-next

		_, _ = fmt.Fprintf(conn, "%x\r\n%s\r\n0\r\n\r\n", len(parts[1]), parts[1])
	}
}

// Accept-Encoding gets to the provider as it was sent, or not at all, and the compressed
// answer comes back with its bytes and its Content-Encoding, whole or in two pieces. The
// second piece only goes out once the caller has read the first.
func TestCompressedStreaming(t *testing.T) {
	t.Parallel()

	for coding, parts := range encoded() {
		checkCompressed(t, coding, parts, nil)
		checkCompressed(t, coding, parts, make(chan struct{}))
	}
}

func checkCompressed(t *testing.T, coding string, parts [2]string, next chan struct{}) {
	t.Helper()

	request := model()
	if coding != "" {
		request.Header = append(request.Header,
			models.HeaderField{Name: "Accept-Encoding", Value: coding})
	}

	client := provider(t, compress(t, coding, parts, next))

	response, answer, err := client.Send(t.Context(), scope(), request)
	if answer == nil {
		t.Fatal(err)

		return
	}

	first := make([]byte, len(parts[0]))
	_, firstErr := io.ReadFull(answer, first)

	if next != nil {
		close(next)
	}

	rest, restErr := io.ReadAll(answer)
	_ = answer.Close()

	got := http.Header(response.Header).Get("Content-Encoding")
	if firstErr != nil || restErr != nil || got != coding ||
		string(first)+string(rest) != parts[0]+parts[1] {
		t.Errorf("%q in two pieces %t: got %q and %q with encoding %q, %v %v",
			coding, next != nil, first, rest, got, firstErr, restErr)
	}
}
