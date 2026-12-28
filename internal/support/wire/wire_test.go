// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package wire_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
)

// nested returns an object that is depth levels deep.
func nested(depth int) string {
	return `{"a":` + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + "}"
}

// sized returns an object of length bytes.
func sized(length int) string {
	return `{"a":"` + strings.Repeat("x", length-len(`{"a":""}`)) + `"}`
}

func TestScan(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		message string
		want    error
	}{
		"object":                 {`{"a":{"b":[1,null,true,"é"]}} `, nil},
		"at the size limit":      {sized(guestconn.MaxMessage), nil},
		"over the size limit":    {sized(guestconn.MaxMessage + 1), wire.ErrMalformed},
		"at the depth limit":     {nested(wire.MaxDepth), nil},
		"over the depth limit":   {nested(wire.MaxDepth + 1), wire.ErrMalformed},
		"nothing":                {"", wire.ErrMalformed},
		"null":                   {`null`, wire.ErrMalformed},
		"cut short":              {`{"a":1`, wire.ErrMalformed},
		"two objects":            {`{}{}`, wire.ErrMalformed},
		"invalid UTF-8":          {"{\"a\":\"\xff\"}", wire.ErrMalformed},
		"duplicate":              {`{"a":1,"a":2}`, wire.ErrDuplicate},
		"case differs":           {`{"a":1,"A":2}`, nil},
		"duplicate, then broken": {`{"a":1,"a":2`, wire.ErrMalformed},
		"duplicate, then deep":   {`{"b":1,"b":` + nested(wire.MaxDepth) + `}`, wire.ErrMalformed},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := wire.Scan([]byte(test.message), guestconn.MaxMessage)
			if !errors.Is(err, test.want) {
				t.Fatalf("Scan = %v, want %v", err, test.want)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	t.Parallel()

	params, err := wire.Decode[guestv1.HelloParams]([]byte(`{"session_seq":3}`))
	if err != nil || params.SessionSeq != 3 {
		t.Fatalf("Decode = %+v, %v", params, err)
	}

	for _, message := range []string{
		`{"session_seq":3,"more":1}`,
		`{"session_seq":"3"}`,
	} {
		params, err = wire.Decode[guestv1.HelloParams]([]byte(message))
		if !errors.Is(err, wire.ErrInvalid) || params.SessionSeq != 0 {
			t.Errorf("Decode(%s) = %+v, %v", message, params, err)
		}
	}
}

func TestDecodeHelloResult(t *testing.T) {
	t.Parallel()

	_, err := wire.DecodeHelloResult([]byte(`{"capabilities":["later"]}`))
	if err != nil {
		t.Errorf("unknown member: %v", err)
	}

	_, err = wire.DecodeHelloResult([]byte(`{"a":1,"a":2}`))
	if !errors.Is(err, wire.ErrDuplicate) {
		t.Errorf("duplicate member: %v", err)
	}
}

func TestErrorTextStaysShort(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("é", 1000)

	for _, message := range []string{`{"` + name + `":1}`, `{"` + name + `":1,"` + name + `":2}`} {
		_, err := wire.Decode[guestv1.HelloParams]([]byte(message))
		if err == nil || len(err.Error()) > 300 {
			t.Errorf("Decode = %v", err)
		}
	}
}

type textError string

func (text textError) Error() string { return string(text) }

// A cut text is still one whole quoted string, with no escape cut in half.
func TestLongErrorTextUnquotes(t *testing.T) {
	t.Parallel()

	for padding := range 6 { // Each puts the cut at another place in an escape.
		err := wire.Invalid(textError(strings.Repeat("x", padding) + strings.Repeat("\u202e", 100)))
		_, quoted, _ := strings.Cut(err.Error(), ": ")

		_, unquoted := strconv.Unquote(quoted)
		if unquoted != nil || len(quoted) > 256 {
			t.Errorf("error = %s", err)
		}
	}
}

// The text of an error can quote the sender, who mustn't break a log line.
func TestErrorTextIsEscaped(t *testing.T) {
	t.Parallel()

	// The decoder's own error quotes the unknown member's name.
	_, decoded := wire.Decode[guestv1.HelloParams](
		[]byte(`{"a\nlevel=ERROR\r\u001b[2J\u2028\u202e":1}`),
	)

	for _, err := range []error{decoded, wire.Invalid(textError("a\nlevel=ERROR\r\x1b[2J\u2028\u202e\xff"))} {
		if !errors.Is(err, wire.ErrInvalid) || !utf8.ValidString(err.Error()) ||
			strings.ContainsFunc(err.Error(), func(r rune) bool { return !strconv.IsGraphic(r) }) {
			t.Errorf("error = %+q", err)
		}
	}
}

func FuzzScan(f *testing.F) {
	f.Add([]byte(`{"a":{"b":[1,null,true,"é"]}}`))
	f.Add([]byte(`{"a":1,"a":2}`))
	f.Add([]byte(nested(wire.MaxDepth + 1)))
	f.Add([]byte("{\"a\":\"\xff\"}"))

	f.Fuzz(func(t *testing.T, data []byte) {
		err := wire.Scan(data, guestconn.MaxMessage)
		if err != nil {
			if !errors.Is(err, wire.ErrMalformed) && !errors.Is(err, wire.ErrDuplicate) {
				t.Fatalf("Scan = %v", err)
			}

			return
		}

		// What passes the scan is JSON that a decode can read.
		_, err = wire.Decode[map[string]any](data)
		if err != nil && !errors.Is(err, wire.ErrInvalid) {
			t.Fatalf("Decode after Scan = %v", err)
		}
	})
}
