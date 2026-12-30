// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

// The check of a container.create request, as the guest's end of the connection
// makes it. It goes when the guest's API has generated types.

import (
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
)

const (
	// The most bytes of a message of the guest's connection.
	maxMessage = 64 << 10
	// The most bytes of an error's text about a request, which can quote it and so
	// must stay small in a log.
	maxDetail = 256
	// The schema's limit on ca_certificate.
	maxCertificate = 8192

	createParams = "ContainerCreateParams"
)

var (
	errSize    = errors.New("the request is over the size limit")
	errInvalid = errors.New("invalid message")
	errHold    = errors.New("hold takes no args, working_dir, security.main, tty or stdin")
	errMain    = errors.New("without hold, args, working_dir and security.main are required")
	errTTY     = errors.New("tty requires stdin")
	errPath    = errors.New("working_dir isn't a clean path")
	errNUL     = errors.New("a NUL in an argument, a variable or a path")
	errCA      = errors.New("ca_certificate isn't just one PEM certificate of an authority")
)

// checkContainer checks the whole request with params as the guest's end of the
// connection does.
func checkContainer(params []byte) error {
	request, err := json.Marshal(guestv1.Request{
		Jsonrpc: guestv1.VersionN20, Id: createID, Method: "container.create", Params: params,
	})
	if err == nil && len(request) > maxMessage {
		err = errSize
	}

	var create guestv1.ContainerCreateParams

	if err == nil {
		err = checkSchema(params, &create)
	}

	if err == nil {
		err = checkRules(create)
	}

	if err != nil {
		return fmt.Errorf("%w: %w", errUnfit, err)
	}

	return nil
}

// checkSchema checks params against the guest's schema, which holds the limits
// that the Go types don't, and then reads them into create. Either error can carry
// text of the request, so both are quoted.
func checkSchema(params []byte, create *guestv1.ContainerCreateParams) error {
	var (
		root, definition jsonschema.Schema
		options          jsonschema.ResolveOptions
		instance         any
	)

	definition.Ref = "https://schemas.afakt.dev/guest/v1/container-create.json#/$defs/" + createParams
	root.Properties = map[string]*jsonschema.Schema{createParams: &definition}
	options.Loader = loadSchema

	resolved, err := root.Resolve(&options)
	if err != nil {
		return fmt.Errorf("guest schemas: %w", err)
	}

	err = json.Unmarshal(params, &instance)
	if err == nil {
		err = resolved.Validate(map[string]any{createParams: instance})
		// The outer two errors only tell where the definition is, and a long message
		// gets cut at its end.
		for range 2 {
			inner := errors.Unwrap(err)
			if inner != nil {
				err = inner
			}
		}
	}

	if err == nil {
		err = json.Unmarshal(params, create, json.RejectUnknownMembers(true))
	}

	if err != nil {
		// Without the chain, no caller can print the full text.
		return fmt.Errorf("%s: %w: %s", createParams, errInvalid, quote(err.Error()))
	}

	return nil
}

// loadSchema reads the guest's schema file that has the name at the end of address.
func loadSchema(address *url.URL) (*jsonschema.Schema, error) {
	var document jsonschema.Schema

	data, err := fs.ReadFile(guestv1.Schemas, path.Base(address.Path))
	if err == nil {
		err = document.UnmarshalJSON(data)
	}

	if err != nil {
		return nil, fmt.Errorf("read schema %s: %w", address, err)
	}

	return &document, nil
}

// quote cuts text short and quotes it, so that nothing in it can break a log
// line. It cuts before it quotes, so that no escape is cut in half.
func quote(text string) string {
	text = text[:min(len(text), maxDetail)]

	for len(strconv.QuoteToGraphic(text)) > maxDetail {
		text = text[:len(text)-1]
	}

	return strconv.QuoteToGraphic(strings.ToValidUTF8(text, ""))
}

// checkRules checks what the schema can't state: hold goes without a main
// process, the main process is complete otherwise, and no private key can be in
// ca_certificate. No error quotes that.
func checkRules(params guestv1.ContainerCreateParams) error {
	err := checkMain(params)
	if err != nil {
		return err
	}

	var (
		dir            string
		args, env, own []string
	)

	if params.WorkingDir != nil {
		dir = *params.WorkingDir
		if path.Clean(dir) != dir {
			return errPath
		}
	}

	if params.CaCertificate != nil && !authority(*params.CaCertificate) {
		return errCA
	}

	if params.Args != nil {
		args = *params.Args
	}

	if params.ImageEnv != nil {
		env = *params.ImageEnv
	}

	if params.Env != nil {
		own = *params.Env
	}

	nul := func(text string) bool { return strings.ContainsRune(text, 0) }
	if slices.ContainsFunc(slices.Concat(args, env, own, []string{dir}), nul) {
		return errNUL
	}

	return nil
}

func checkMain(params guestv1.ContainerCreateParams) error {
	parts := []bool{params.Args != nil, params.WorkingDir != nil, params.Security.Main != nil}

	switch {
	case params.Hold:
		if slices.Contains(parts, true) || params.Tty || params.Stdin {
			return errHold
		}
	case slices.Contains(parts, false):
		return errMain
	case params.Tty && !params.Stdin:
		return errTTY
	}

	return nil
}

// authority reports whether text is exactly one certificate of an authority.
// Decode skips what's in front of a block, so the comparison finds that, as well
// as headers and anything behind the block.
func authority(text string) bool {
	block, _ := pem.Decode([]byte(text))
	if block == nil || len(text) > maxCertificate {
		return false
	}

	only := pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: block.Bytes}
	if string(pem.EncodeToMemory(&only)) != text {
		return false
	}

	certificate, err := x509.ParseCertificate(block.Bytes)

	return err == nil && certificate != nil && certificate.IsCA
}
