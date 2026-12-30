// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sshkey_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/sshkey"
)

const comment = "made-up-comment-77aa"

func TestAccepted(t *testing.T) {
	t.Parallel()

	_, edwards, err := ed25519.GenerateKey(rand.Reader)
	requireOK(t, err)

	keys := map[string]crypto.PrivateKey{"Ed25519": edwards, "RSA": rsaKey(t, 2048)}
	for _, curve := range []elliptic.Curve{elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		keys["ECDSA "+curve.Params().Name], err = ecdsa.GenerateKey(curve, rand.Reader)
		requireOK(t, err)
	}

	provider := sshkey.New()

	for name, key := range keys {
		text := openSSH(t, key)

		for _, given := range []string{
			text, strings.TrimRight(text, "\n"), text + "\n\r\n",
			strings.ReplaceAll(text, "\n", "\r\n"),
		} {
			result, err := provider.Complete(secrets.TextData("privateKey", given))
			if err != nil || result.Data.Text("privateKey") != given {
				t.Errorf("%s: %v", name, err)

				continue
			}

			_, err = provider.Check(t.Context(), "", result.Data)
			if err != nil {
				t.Errorf("%s: check: %v", name, err)
			}
		}
	}
}

func TestRefused(t *testing.T) {
	t.Parallel()

	_, edwards, err := ed25519.GenerateKey(rand.Reader)
	requireOK(t, err)

	good := openSSH(t, edwards)
	locked, err := ssh.MarshalPrivateKeyWithPassphrase(edwards, comment, []byte("made-up"))
	requireOK(t, err)

	public, err := ssh.NewPublicKey(edwards.Public())
	requireOK(t, err)

	app := rsaKey(t, 2048)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(app)
	requireOK(t, err)

	const (
		format = "give one private key in OpenSSH's format, and nothing else"
		kind   = "this isn't an Ed25519, ECDSA, or RSA key that afakt can read"
	)

	for name, test := range map[string]struct{ text, want string }{
		"a passphrase": {
			string(pem.EncodeToMemory(locked)), "the key has a passphrase, so make one without it",
		},
		"DSA":             {dsaKey(), kind},
		"short RSA":       {openSSH(t, rsaKey(t, 1024)), "an RSA key needs at least 2,048 bits"},
		"a public key":    {string(ssh.MarshalAuthorizedKey(public)), format},
		"two keys":        {good + openSSH(t, edwards), format},
		"text after":      {good + comment + "\n", format},
		"space after":     {strings.TrimRight(good, "\n") + " \n", format},
		"text before":     {comment + "\n" + good, format},
		"App's PKCS #1":   {block("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(app)), format},
		"App's PKCS #8":   {block("PRIVATE KEY", pkcs8), format},
		"not a key":       {block("OPENSSH PRIVATE KEY", []byte(comment)), kind},
		"not PEM":         {comment, format},
		"an empty string": {"", format},
	} {
		provider := sshkey.New()
		data := secrets.TextData("privateKey", test.text)

		_, completed := provider.Complete(data)
		_, checked := provider.Check(t.Context(), "", data)

		for _, err := range []error{completed, checked} {
			var failure *secrets.Error
			if !errors.As(err, &failure) || failure.Code != secrets.ValueInvalid ||
				failure.Detail != "privateKey: "+test.want {
				t.Errorf("%s: %v", name, err)
			}

			checkNoLine(t, name, test.text, err.Error())
		}
	}
}

// checkNoLine expects no line of the key, and not its comment, in the output.
func checkNoLine(t *testing.T, name, key, output string) {
	t.Helper()

	for _, line := range append(strings.Fields(key), comment) {
		if len(line) > 16 && strings.Contains(output, line) {
			t.Errorf("%s: %q has %q", name, output, line)
		}
	}
}

func openSSH(t *testing.T, key crypto.PrivateKey) string {
	t.Helper()

	encoded, err := ssh.MarshalPrivateKey(key, comment)
	requireOK(t, err)

	return string(pem.EncodeToMemory(encoded))
}

func block(label string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: label, Headers: nil, Bytes: der}))
}

func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, bits)
	requireOK(t, err)

	return key
}

// dsaKey writes a DSA key in OpenSSH's format, which the library can't do. Its numbers are
// made up, because the parser refuses the type before it reads them.
func dsaKey() string {
	number := big.NewInt(7)

	public := ssh.Marshal(struct {
		Name       string
		P, Q, G, Y *big.Int
	}{"ssh-dss", number, number, number, number})

	private := ssh.Marshal(struct {
		Check1, Check2 uint32
		Name           string
		P, Q, G, Y, X  *big.Int
		Comment        string
	}{1, 1, "ssh-dss", number, number, number, number, number, comment})
	for pad := byte(1); len(private)%8 != 0; pad++ {
		private = append(private, pad)
	}

	file := ssh.Marshal(struct {
		Cipher, KDF, Options string
		Keys                 uint32
		Public, Private      []byte
	}{"none", "none", "", 1, public, private})

	return block("OPENSSH PRIVATE KEY", append([]byte("openssh-key-v1\x00"), file...))
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
