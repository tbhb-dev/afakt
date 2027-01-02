// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package strictjson

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

type params struct {
	Sequence int `json:"sequence"`
}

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

	const maxBytes, maxDepth = 64 << 10, 64

	tests := map[string]struct {
		message string
		want    error
	}{
		"object":                 {`{"a":{"b":[1,null,true,"é"]}} `, nil},
		"at the size limit":      {sized(maxBytes), nil},
		"over the size limit":    {sized(maxBytes + 1), ErrMalformed},
		"at the depth limit":     {nested(maxDepth), nil},
		"over the depth limit":   {nested(maxDepth + 1), ErrMalformed},
		"nothing":                {"", ErrMalformed},
		"null":                   {`null`, ErrMalformed},
		"cut short":              {`{"a":1`, ErrMalformed},
		"two objects":            {`{}{}`, ErrMalformed},
		"invalid UTF-8":          {"{\"a\":\"\xff\"}", ErrMalformed},
		"duplicate":              {`{"a":1,"a":2}`, ErrDuplicate},
		"case differs":           {`{"a":1,"A":2}`, nil},
		"duplicate, then broken": {`{"a":1,"a":2`, ErrMalformed},
		"duplicate, then deep":   {`{"b":1,"b":` + nested(maxDepth) + `}`, ErrMalformed},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := Scan([]byte(test.message), Limits{Bytes: maxBytes, Depth: maxDepth})
			if !errors.Is(err, test.want) {
				t.Fatalf("Scan = %v, want %v", err, test.want)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	t.Parallel()

	var decoded params

	err := decodeInto(&decoded, []byte(`{"sequence":3}`))
	if err != nil || decoded.Sequence != 3 {
		t.Fatalf("Decode = %+v, %v", decoded, err)
	}

	for _, message := range []string{
		`{"sequence":3,"more":1}`,
		`{"sequence":"3"}`,
		`{"Sequence":3}`,
	} {
		var refused params

		err = decodeInto(&refused, []byte(message))
		if !errors.Is(err, ErrInvalid) || refused.Sequence != 0 {
			t.Errorf("Decode(%s) = %+v, %v", message, refused, err)
		}
	}
}

func TestErrorTextStaysShort(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("é", 1000)

	for _, message := range []string{`{"` + name + `":1}`, `{"` + name + `":1,"` + name + `":2}`} {
		data := []byte(message)

		err := Scan(data, Limits{Bytes: 64 << 10, Depth: 64})
		if err == nil {
			err = decodeInto(new(params), data)
		}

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
		err := Invalid(textError(strings.Repeat("x", padding) + strings.Repeat("\u202e", 100)))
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
	decoded := decodeInto(new(params),
		[]byte(`{"a\nlevel=ERROR\r\u001b[2J\u2028\u202e":1}`),
	)

	for _, err := range []error{decoded, Invalid(textError("a\nlevel=ERROR\r\x1b[2J\u2028\u202e\xff"))} {
		if !errors.Is(err, ErrInvalid) || !utf8.ValidString(err.Error()) ||
			strings.ContainsFunc(err.Error(), func(r rune) bool { return !strconv.IsGraphic(r) }) {
			t.Errorf("error = %+q", err)
		}
	}
}

func FuzzScan(f *testing.F) {
	const maxBytes, maxDepth = 64 << 10, 64

	f.Add([]byte(`{"a":{"b":[1,null,true,"é"]}}`))
	f.Add([]byte(`{"a":1,"a":2}`))
	f.Add([]byte(nested(maxDepth + 1)))
	f.Add([]byte("{\"a\":\"\xff\"}"))

	f.Fuzz(func(t *testing.T, data []byte) {
		err := Scan(data, Limits{Bytes: maxBytes, Depth: maxDepth})
		if err != nil {
			if !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrDuplicate) {
				t.Fatalf("Scan = %v", err)
			}

			return
		}

		// What passes the scan is JSON that a decode can read.
		err = decodeInto(new(map[string]any), data)
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Fatalf("Decode after Scan = %v", err)
		}
	})
}
