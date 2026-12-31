// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// How the proofs of a request are read, and how a refused one is answered.

package worker

import (
	"bytes"
	"crypto"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// peek reads the body of a request whose proof is partly in it, up to its limit, and
// leaves the request with the same bytes for what comes after.
func peek(request *http.Request, into any) error {
	tooLarge := problemdetails.New(http.StatusRequestEntityTooLarge, "RequestTooLarge",
		"the request is too large")

	// Before it reads, so that a client that waits for "100 Continue" sends nothing.
	if request.ContentLength > bodyLimit {
		return tooLarge
	}

	raw, err := io.ReadAll(io.LimitReader(request.Body, bodyLimit+1))

	switch {
	case err != nil:
		return invalid()
	case len(raw) > bodyLimit:
		return tooLarge
	}

	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))

	// The handler's decoder reads the first value of the body too.
	if json.NewDecoder(bytes.NewReader(raw)).Decode(into) != nil {
		return invalid()
	}

	return nil
}

// address is the IP address of a request's caller, or empty.
func address(request *http.Request) string {
	from, err := netip.ParseAddrPort(request.RemoteAddr)
	if err != nil {
		return ""
	}

	return from.Addr().WithZone("").Unmap().String()
}

// bearer reads the one Authorization header of a request. It refuses one that
// doesn't have Bearer and a token in the form of a JWT.
func bearer(request *http.Request) (string, bool) {
	values := request.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}

	token, ok := strings.CutPrefix(values[0], "Bearer ")

	return token, ok && compactJWT(token)
}

// compactJWT says whether a token has three parts and isn't too long.
func compactJWT(token string) bool {
	return len(token) <= proofLimit && strings.Count(token, ".") == 2
}

// block reads text that is one PEM block of a type, without anything around it.
func block(text, kind string) ([]byte, error) {
	decoded, rest := pem.Decode([]byte(text))
	if decoded == nil || decoded.Type != kind || len(rest) > 0 ||
		!strings.HasPrefix(text, "-----BEGIN ") {
		return nil, invalid()
	}

	return decoded.Bytes, nil
}

func certificateRequest(text string) (*x509.CertificateRequest, error) {
	der, err := block(text, "CERTIFICATE REQUEST")
	if err != nil {
		return nil, err
	}

	request, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, invalid()
	}

	return request, nil
}

// publicKey reads a public key, and returns it also in the form that the records
// keep.
func publicKey(text string) (crypto.PublicKey, []byte, error) {
	der, err := block(text, "PUBLIC KEY")
	if err != nil {
		return nil, nil, err
	}

	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, nil, invalid()
	}

	return key, der, nil
}

// refusal answers an error of a check: answer for a proof that isn't accepted,
// and otherwise a failure of the server.
func refusal(err, answer error) error {
	if found, ok := errors.AsType[*RefusalError](err); ok {
		return &refused{answer: answer, refusal: *found}
	}

	if errors.Is(err, ErrProofRefused) {
		return refuse(answer, "proof")
	}

	return errProofUnchecked
}

func invalidToken() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidToken",
		"the request needs a join token that this server accepts now")
}

func invalidStatement() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidStatement",
		"the request needs a statement that the lasting key signed for it")
}

func invalidCertificate() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidCertificate",
		"the connection needs a certificate of a worker that works now")
}
