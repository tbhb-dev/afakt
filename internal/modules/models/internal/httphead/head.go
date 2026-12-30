// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package httphead reads an HTTP/1.1 request head from a sender that isn't trusted.
// Unlike net/http, it keeps every field line in its order and case, and it
// refuses whatever another server might frame differently: bare CR or LF, folded
// lines, two lengths, a length with chunks, and every target but the origin form.
// It leaves the body to its caller.
package httphead

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
)

const (
	// Limit is the most bytes a head may take, with its empty last line.
	Limit = 64 << 10
	// Chunked is the length of a body that comes in chunks.
	Chunked = -1

	crlf   = "\r\n"
	spaces = " \t"
	// The characters of a token in RFC 9110.
	tchar = "!#$%&'*+-.^_`|~0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

var (
	// ErrInvalid reports a request that breaks a rule of this package.
	ErrInvalid = errors.New("invalid request")
	// ErrTooLarge reports a head of more than [Limit] bytes.
	ErrTooLarge = errors.New("request head too large")
)

// Field is one field line of a head.
type Field struct {
	Line  string // The line as sent, without its CRLF.
	Name  string // The name as sent.
	Value string // The value without the spaces and tabs around it.
}

// Head is the head of a request. Its version is always HTTP/1.1.
type Head struct {
	Method string
	Target string // In origin form: a path and perhaps a query.
	Host   string // The value of the one Host field.
	Fields []Field
	Length int64 // The bytes of the body, or [Chunked].
}

// Read reads one head from source and leaves the body there. It returns [io.EOF]
// when source ends before the first byte.
func Read(source *bufio.Reader) (Head, error) {
	line, err := readLine(source, Limit)
	if err != nil {
		return Head{}, err
	}

	var head Head

	err = head.requestLine(line)
	if err != nil {
		return Head{}, err
	}

	for room := Limit - len(line) - len(crlf); ; room -= len(line) + len(crlf) {
		line, err = readLine(source, room)
		if err != nil {
			return Head{}, unexpected(err)
		}

		if line == "" {
			break
		}

		field, err := parseField(line)
		if err != nil {
			return Head{}, err
		}

		head.Fields = append(head.Fields, field)
	}

	err = head.frame()
	if err != nil {
		return Head{}, err
	}

	return head, nil
}

// readLine returns the next line without its CRLF, if both take at most room
// bytes. It returns a bare [io.EOF] only when there's nothing left to read.
func readLine(source *bufio.Reader, room int) (string, error) {
	var line []byte

	for {
		part, err := source.ReadSlice('\n')
		line = append(line, part...)

		switch {
		case len(line) > room:
			return "", ErrTooLarge
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF) && len(line) == 0:
			return "", io.EOF
		case err != nil:
			return "", unexpected(err)
		}

		text, ended := strings.CutSuffix(string(line), crlf)
		if !ended || strings.Contains(text, "\r") {
			return "", invalid("a bare CR or LF")
		}

		return text, nil
	}
}

func (h *Head) requestLine(line string) error {
	method, rest, _ := strings.Cut(line, " ")
	target, version, _ := strings.Cut(rest, " ")

	switch {
	// CONNECT would turn what follows the head into a tunnel.
	case !isToken(method) || method == "CONNECT":
		return invalid("the method")
	case version != "HTTP/1.1":
		return invalid("the version")
	case !isOriginForm(target):
		return invalid("the target")
	}

	h.Method, h.Target = method, target

	return nil
}

func isOriginForm(target string) bool {
	unsafe := func(r rune) bool { return r <= ' ' || r > '~' || r == '#' }
	if !strings.HasPrefix(target, "/") || strings.ContainsFunc(target, unsafe) {
		return false
	}

	_, err := url.ParseRequestURI(target) // It refuses a broken escape.

	return err == nil
}

func isToken(text string) bool { return text != "" && strings.Trim(text, tchar) == "" }

func parseField(line string) (Field, error) {
	// A folded line and a space before the colon both leave no token as name.
	name, value, colon := strings.Cut(line, ":")
	value = strings.Trim(value, spaces)
	control := func(r rune) bool { return r < ' ' && r != '\t' || r == '\x7f' }

	if !colon || !isToken(name) || strings.ContainsFunc(value, control) {
		return Field{}, invalid("a field line")
	}

	return Field{Line: line, Name: name, Value: value}, nil
}

// values returns the value of each field called name, in any case.
func (h *Head) values(name string) []string {
	var values []string

	for _, field := range h.Fields {
		if strings.EqualFold(field.Name, name) {
			values = append(values, field.Value)
		}
	}

	return values
}

// frame sets the host and the length from the fields.
func (h *Head) frame() error {
	hosts, lengths := h.values("Host"), h.values("Content-Length")
	codings := h.values("Transfer-Encoding")

	switch {
	case len(hosts) != 1:
		return invalid("not one Host field")
	case len(h.values("Trailer")) > 0:
		return invalid("trailers")
	case len(lengths)+len(codings) > 1:
		return invalid("more than one length or coding")
	case len(codings) == 1:
		// The token test keeps out what only Unicode folds to "chunked".
		if !isToken(codings[0]) || !strings.EqualFold(codings[0], "chunked") {
			return invalid("the transfer coding")
		}

		h.Length = Chunked
	case len(lengths) == 1:
		length, err := strconv.ParseUint(lengths[0], 10, 63) // Digits only.
		if err != nil {
			return invalid("the content length")
		}

		h.Length = int64(length)
	}

	h.Host = hosts[0]

	return nil
}

func invalid(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }

// unexpected reports a failed read inside a request, where no end is expected.
func unexpected(err error) error {
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}

	return fmt.Errorf("read the request: %w", err)
}
