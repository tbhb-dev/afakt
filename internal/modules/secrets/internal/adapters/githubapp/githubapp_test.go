// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapp_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/githubapp"
)

const (
	pkcs1 = "RSA PRIVATE KEY"
	pkcs8 = "PRIVATE KEY"
)

func TestAccepted(t *testing.T) {
	t.Parallel()

	key := rsaKey(t, 2048)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	requireOK(t, err)

	provider := githubapp.New()

	for _, text := range []string{
		block(pkcs1, x509.MarshalPKCS1PrivateKey(key)), block(pkcs8, der),
	} {
		for _, given := range []string{
			text, strings.TrimRight(text, "\n"), text + "\n\r\n",
			strings.ReplaceAll(text, "\n", "\r\n"),
		} {
			data := secrets.NewData(map[string]any{"appID": 7.0, "privateKey": given})

			result, err := provider.Complete(data)
			encoded, encodeErr := result.Data.Encode()

			if err != nil || encodeErr != nil || result.Data.Text("privateKey") != given ||
				!strings.HasPrefix(string(encoded), `{"appID":7,`) {
				t.Errorf("%v, %v", err, encodeErr)
			}
		}
	}

	// Nothing can ask GitHub about the key yet.
	_, err = provider.Check(t.Context(), "", secrets.TextData("privateKey", "made-up"))

	var failure *secrets.Error
	if !errors.As(err, &failure) || failure.Code != secrets.CheckFailed {
		t.Errorf("check: %v", err)
	}
}

func TestRefused(t *testing.T) {
	t.Parallel()

	key := rsaKey(t, 2048)
	good := block(pkcs1, x509.MarshalPKCS1PrivateKey(key))

	_, edwards, err := ed25519.GenerateKey(rand.Reader)
	requireOK(t, err)

	other, err := x509.MarshalPKCS8PrivateKey(edwards)
	requireOK(t, err)

	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	requireOK(t, err)

	short := block(pkcs1, x509.MarshalPKCS1PrivateKey(rsaKey(t, 1024)))
	legacy := string(pem.EncodeToMemory(&pem.Block{
		Type: pkcs1, Bytes: x509.MarshalPKCS1PrivateKey(key),
		Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-256-CBC,00"},
	}))

	const (
		one        = "give one RSA private key as PEM, and nothing else"
		unreadable = "this isn't an RSA private key that afakt can read"
		locked     = "the key has a passphrase, so give one without it"
	)

	for name, test := range map[string]struct{ text, want string }{
		"a passphrase":       {legacy, locked},
		"a PKCS #8 phrase":   {block("ENCRYPTED PRIVATE KEY", other), locked},
		"short RSA":          {short, "an RSA key needs at least 2,048 bits"},
		"Ed25519":            {block(pkcs8, other), unreadable},
		"broken":             {block(pkcs1, other), unreadable},
		"a public key":       {block("PUBLIC KEY", public), one},
		"an SSH key":         {block("OPENSSH PRIVATE KEY", []byte("made-up-ssh-key")), one},
		"two keys":           {good + good, one},
		"text after":         {good + "made-up-comment-77aa\n", one},
		"text before":        {"made-up-comment-77aa\n" + good, one},
		"not PEM":            {"made-up-comment-77aa", one},
		"a broken one first": {"-----BEGIN " + pkcs1 + "-----\n" + good, one},
	} {
		_, err := githubapp.New().Complete(secrets.TextData("privateKey", test.text))

		var failure *secrets.Error
		if !errors.As(err, &failure) || failure.Code != secrets.ValueInvalid ||
			failure.Detail != "privateKey: "+test.want {
			t.Errorf("%s: %v", name, err)

			continue
		}

		for line := range strings.SplitSeq(test.text, "\n") {
			if len(line) > 40 && strings.Contains(err.Error(), line) {
				t.Errorf("%s: %v has a line of the key", name, err)
			}
		}
	}
}

func block(label string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: label, Headers: nil, Bytes: der}))
}

func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil || key == nil {
		t.Fatal(err)

		return new(rsa.PrivateKey) // For nilaway, which doesn't see that Fatal ends the test.
	}

	return key
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
