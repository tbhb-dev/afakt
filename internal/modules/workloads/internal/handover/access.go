// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package handover

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"time"
)

// MaxAccess is the most bytes of an [Access] as JSON. A token has at most 4 KiB, and
// a trust bundle a few certificates.
const (
	MaxAccess         = 32 << 10
	maxAccessLifetime = 24 * time.Hour
)

// The errors have no part of the document, which holds a token.
var (
	errAccess   = errors.New("the worker's document for the workload API isn't a valid one")
	errNoAccess = errors.New("the worker's document for the workload API didn't arrive in time")
)

// Access is what a worker gives the supervisor of an instance, so that it reaches the
// workload API. It's the one secret that the worker passes to a supervisor.
type Access struct {
	// Token is the supervisor's token for the workload API.
	Token Token
	// ExpiresIn is how long Token lasts, counted from the arrival of the answer.
	ExpiresIn time.Duration
	// TrustDomain is the deployment of the server, and TrustBundle the certificates
	// of its authority as JSON in the SPIFFE format.
	TrustDomain string
	TrustBundle []byte
	// Origin is the address of the workload API, such as https://HOST:PORT.
	Origin string
}

// wireAccess is an Access as JSON, with its token as it is.
type wireAccess struct {
	Token       string         `json:"token"`
	ExpiresInMs int64          `json:"expiresInMs"`
	TrustDomain string         `json:"trustDomain"`
	TrustBundle jsontext.Value `json:"trustBundle"`
	Origin      string         `json:"origin"`
}

// Encode writes the document at once, token included, to the supervisor's pipe. The
// pipe then stays open, and nothing else goes over it.
func (a Access) Encode(writer io.Writer) error {
	if a.ExpiresIn <= 0 || a.ExpiresIn > maxAccessLifetime {
		return errAccess
	}

	var document bytes.Buffer

	defer func() { clear(document.Bytes()) }()

	err := json.MarshalWrite(&document, wireAccess{
		Token: a.Token.Reveal(), ExpiresInMs: a.ExpiresIn.Milliseconds(),
		TrustDomain: a.TrustDomain, TrustBundle: a.TrustBundle, Origin: a.Origin,
	})
	if err != nil || document.Len() > MaxAccess {
		return errAccess // The encoder's own error can quote a secret.
	}

	_, err = writer.Write(document.Bytes())
	if err != nil {
		return fmt.Errorf("write the document for the workload API: %w", err)
	}

	return nil
}

// ReceiveAccess reads the one document at the start of from, which has limit to
// arrive whole. It doesn't wait for the end of from, so that from can say later
// when its writer has gone. After an error, a read of from may still be open.
func ReceiveAccess(from io.Reader, limit time.Duration) (Access, error) {
	type result struct {
		access Access
		err    error
	}

	received := make(chan result, 1)

	go func() {
		access, err := decodeAccess(from)
		received <- result{access, err}
	}()

	select {
	case got := <-received:
		return got.access, got.err
	case <-time.After(limit):
		return Access{}, errNoAccess
	}
}

func decodeAccess(from io.Reader) (Access, error) {
	var got wireAccess

	// A longer document ends in the middle for the decoder.
	err := json.UnmarshalDecode(jsontext.NewDecoder(io.LimitReader(from, MaxAccess)), &got,
		json.RejectUnknownMembers(true))
	expiresIn := time.Duration(got.ExpiresInMs) * time.Millisecond

	if err != nil || got.Token == "" || got.ExpiresInMs <= 0 || expiresIn > maxAccessLifetime ||
		got.TrustDomain == "" || len(got.TrustBundle) == 0 || got.Origin == "" {
		return Access{}, errAccess
	}

	return Access{
		Token: NewToken(got.Token), ExpiresIn: expiresIn, TrustDomain: got.TrustDomain,
		TrustBundle: got.TrustBundle, Origin: got.Origin,
	}, nil
}
