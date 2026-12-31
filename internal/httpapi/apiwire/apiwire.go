// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apiwire holds what the handlers of the API share. It checks a request's
// body against the closed schema of its route, which the generated decoder
// doesn't, and it writes a module's codes as the API spells them.
package apiwire

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"
	"go.yaml.in/yaml/v3"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// Route is a route with a body, and the path of the body's schema.
type Route struct {
	Schema string
	// Limit is the most bytes that the body has, when the route has a lower
	// limit than its server. Zero is none.
	Limit int
	// Refusal says why a body that fails the schema gets no answer, when the
	// route has a better one than InvalidRequest. It returns nil otherwise.
	Refusal func(body []byte) error
}

// Guard refuses a body that doesn't fit the schema of its route, by the mux's
// pattern, before next decodes it. An empty body is for next to judge. No answer
// quotes the body. It resolves every schema now.
func Guard(
	files fs.FS, routes map[string]Route, problems problemdetails.Errors,
) (func(next http.Handler) http.Handler, error) {
	resolved := make(map[string]*jsonschema.Resolved, len(routes))

	for pattern, route := range routes {
		schema, err := resolve(files, route.Schema)
		if err != nil {
			return nil, err
		}

		resolved[pattern] = schema
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			schema := resolved[request.Pattern]
			if schema == nil {
				next.ServeHTTP(writer, request)

				return
			}

			route := routes[request.Pattern]

			body, err := io.ReadAll(request.Body)
			switch {
			case err != nil || len(body) == 0:
			case route.Limit > 0 && len(body) > route.Limit:
				err = problemdetails.New(http.StatusBadRequest, "InvalidRequest",
					"the body is over the limit of this route")
			default:
				err = check(schema, body, route.Refusal)
			}

			if err != nil {
				problems.Request(writer, request, err)

				return
			}

			request.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(writer, request)
		})
	}, nil
}

func check(schema *jsonschema.Resolved, body []byte, refusal func([]byte) error) error {
	var value any

	// The second version refuses a name that's there twice. No error leaves
	// here, because each can quote the body.
	invalid := json.Unmarshal(body, &value) != nil || schema.Validate(value) != nil
	if !invalid {
		return nil
	}

	if refusal != nil {
		err := refusal(body)
		if err != nil {
			return err
		}
	}

	return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
		"the body doesn't fit the schema of this route")
}

// resolve reads a schema and every file that it refers to.
func resolve(files fs.FS, name string) (*jsonschema.Resolved, error) {
	load := func(address *url.URL) (*jsonschema.Schema, error) {
		return read(files, strings.TrimPrefix(address.Path, "/"))
	}

	schema, err := read(files, name)
	if err != nil {
		return nil, err
	}

	var options jsonschema.ResolveOptions

	options.BaseURI, options.Loader = "file:///"+name, load

	resolved, err := schema.Resolve(&options)
	if err != nil {
		return nil, fmt.Errorf("resolve the schema %s: %w", name, err)
	}

	return resolved, nil
}

func read(files fs.FS, name string) (*jsonschema.Schema, error) {
	var (
		document any
		schema   jsonschema.Schema
	)

	data, err := fs.ReadFile(files, name)
	if err == nil {
		err = yaml.Unmarshal(data, &document)
	}

	if err == nil {
		data, err = json.Marshal(document)
	}

	if err == nil {
		err = schema.UnmarshalJSON(data)
	}

	if err != nil {
		return nil, fmt.Errorf("read the schema %s: %w", name, err)
	}

	return &schema, nil
}

// Code writes a module's code, such as deadline-exceeded, as the API spells it:
// DeadlineExceeded.
func Code(code string) string {
	var text strings.Builder

	for word := range strings.SplitSeq(code, "-") {
		for i, letter := range word {
			if i == 0 {
				letter = unicode.ToUpper(letter)
			}

			text.WriteRune(letter)
		}
	}

	return text.String()
}

// Reason reads a code of the API as a module writes it. [Code] of the answer is
// the same code again.
func Reason(code string) string {
	var text strings.Builder

	for i, letter := range code {
		if unicode.IsUpper(letter) && i > 0 {
			text.WriteByte('-')
		}

		text.WriteRune(unicode.ToLower(letter))
	}

	return text.String()
}
