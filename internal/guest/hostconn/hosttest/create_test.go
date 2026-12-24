// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"reflect"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// authority makes the certificate of an authority, in PEM.
func authority(t *testing.T, name string) string {
	t.Helper()

	var template x509.Certificate

	template.IsCA, template.BasicConstraintsValid = true, true
	template.Subject.CommonName = name

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: der}))
}

// The host sends no container.create that the guest would refuse, and none that
// doesn't fit the schema. The session goes on after each.
func TestCreateIsChecked(t *testing.T) {
	t.Parallel()

	_, other, err := shared.New() // its certificate isn't an authority's
	if err != nil {
		t.Fatal(err)
	}

	session, control := execSession(t)
	arrived := make(chan guestv1.ContainerCreateParams, 1)

	answers := calls()
	answers.ContainerCreate = func(
		_ context.Context, params guestv1.ContainerCreateParams,
	) (guestv1.ContainerCreateResult, error) {
		arrived <- params

		return guestv1.ContainerCreateResult{Applied: params.Security}, nil
	}

	go func() { _ = session.Serve(t.Context(), hostconn.Calls(answers)) }()

	good, name := authority(t, ""), []string{"llm.afakt.internal"}

	for _, test := range []struct {
		certificate *string
		names       *[]string
		sent        bool
	}{
		{new(string(other.ClientCertificate)), &name, false},
		{new(good + string(other.ClientKey)), &name, false},
		{new(authority(t, strings.Repeat("a", 8192))), &name, false},
		{new(""), &name, false},
		{&good, new([]string{"LLM.afakt.internal"}), false},
		{&good, &name, true},
		{nil, nil, true},
	} {
		//nolint:exhaustruct_v5 // the required ones, and the two
		params := guestv1.ContainerCreateParams{
			Name: "a", Disk: "a", Digest: "sha256:" + strings.Repeat("0", 64), User: "1000", Hold: true,
			Security: guestv1.Security{Exec: guestv1.TaskSecurity{Landlock: "none"}, Main: nil},
			Names:    test.names, CaCertificate: test.certificate,
		}

		err := control.Call(t.Context(), "container.create", params, nil)

		if test.sent {
			if got := <-arrived; err != nil || !reflect.DeepEqual(got, params) {
				t.Errorf("sent %v, got %v: %v", params, got, err)
			}

			continue
		}

		if !errors.Is(err, guestconn.ErrNotSent) || len(arrived) != 0 {
			t.Fatalf("%v wasn't refused on the host: %v", test, err)
		}

		// Each base64 of DER begins with MI.
		if text := err.Error(); strings.Contains(text, "BEGIN") || strings.Contains(text, "MI") {
			t.Error("the error quotes the certificate:", text)
		}
	}

	err = control.Call(t.Context(), "container.create", struct{}{}, nil)
	if !errors.Is(err, guestconn.ErrNotSent) {
		t.Error("params of another type:", err)
	}
}
