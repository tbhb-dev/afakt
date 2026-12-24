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
	"fmt"
	"reflect"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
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

// notSent reports whether the host refused a call without quoting a certificate
// or a key. Each base64 of DER begins with MI.
func notSent(err error) bool {
	text := fmt.Sprint(err)

	return errors.Is(err, guestconn.ErrNotSent) &&
		!strings.Contains(text, "BEGIN") && !strings.Contains(text, "MI")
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

	go func() { _ = session.Serve(t.Context(), answers) }()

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
			Name: "a", Disk: "a", Digest: "sha256:" + strings.Repeat("0", 64), User: "1000",
			Hold: true, Names: test.names, CaCertificate: test.certificate,
		}
		params.Security.Exec.Landlock = guestv1.LandlockRulesNone

		err := control.Call(t.Context(), "container.create", params, nil)

		if test.sent {
			if got := <-arrived; err != nil || !reflect.DeepEqual(got, params) {
				t.Errorf("sent %v, got %v: %v", params, got, err)
			}

			continue
		}

		if !notSent(err) || len(arrived) != 0 {
			t.Fatalf("%v wasn't refused on the host, or the error quotes it: %v", test, err)
		}
	}

	err = control.Call(t.Context(), "container.create", struct{}{}, nil)
	if !notSent(err) {
		t.Error("params of another type:", err)
	}
}
