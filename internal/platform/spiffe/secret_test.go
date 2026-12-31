// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// printed is every way that a value gets into a text.
func printed(tb testing.TB, value any) []string {
	tb.Helper()

	var text, structured bytes.Buffer

	slog.New(slog.NewTextHandler(&text, nil)).Info("value", "value", value)
	slog.New(slog.NewJSONHandler(&structured, nil)).Info("value", "value", value)

	data, err := json.Marshal(value)
	must(tb, err)

	const ways = 13

	lines := make([]string, 0, ways)
	lines = append(lines, text.String(), structured.String(), string(data), fmt.Sprint(value))

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%p"} {
		lines = append(lines, fmt.Sprintf(verb, value))
	}

	return lines
}

// forms are the ways that a value could show up in a text.
func forms(value string) []string {
	found := []string{value, fmt.Sprintf("%x", value), fmt.Sprintf("%X", value)}

	for part := range strings.SplitSeq(value, ".") {
		// A part as short as this would also match by chance.
		if len(part) > 20 {
			found = append(found, part)
		}
	}

	if block, _ := pem.Decode([]byte(value)); block != nil {
		found = append(found, base64.StdEncoding.EncodeToString(block.Bytes)[:40])
	}

	return found
}

func absent(tb testing.TB, lines []string, values ...string) {
	tb.Helper()

	for _, value := range values {
		for _, form := range forms(value) {
			for _, line := range lines {
				if strings.Contains(line, form) {
					tb.Errorf("a secret is in %q", line)
				}
			}
		}
	}
}

const sentence = "a value that no text may ever show"

func TestSecretsReveal(t *testing.T) {
	t.Parallel()

	var (
		nothing spiffe.Secret
		noKey   spiffe.Key
	)

	secret := spiffe.NewSecret(sentence)
	if secret.Reveal() != sentence || nothing.Reveal() != "" || noKey.Reveal() != nil {
		t.Error("Reveal doesn't give the value")
	}

	if secret.String() != "[secret]" || noKey.String() != "[secret]" {
		t.Error("String gives more than [secret]")
	}
}

func TestSecretsPrintAsSecret(t *testing.T) {
	t.Parallel()

	secret := spiffe.NewSecret(sentence)
	key, _ := spiffetest.NewKey(t)

	for _, held := range []any{secret, &secret, key, &key} {
		for _, line := range printed(t, held) {
			// %p shows a type and an address, and never calls a method.
			if !strings.Contains(line, "[secret]") && !strings.Contains(line, "0x") {
				t.Errorf("%T prints as %q", held, line)
			}
		}
	}
}

// Inside another value, fmt can't always call the methods, and shows an address.
func TestSecretsInsideValuesDoNotPrint(t *testing.T) {
	t.Parallel()

	secret := spiffe.NewSecret(sentence)
	key, _ := spiffetest.NewKey(t)

	der, err := x509.MarshalPKCS8PrivateKey(key.Reveal())
	must(t, err)

	holder := struct {
		Shown  spiffe.Secret
		hidden spiffe.Secret
		key    spiffe.Key
		Keys   []spiffe.Key
	}{secret, secret, key, []spiffe.Key{key}}
	private := fmt.Sprintf("%v", key.Reveal())

	for _, held := range []any{secret, &secret, holder, []any{secret, key}, newDeployment(t)} {
		lines := printed(t, held)
		absent(t, lines, sentence, string(der))
		absent(t, lines, private[len(private)-30:])
	}
}

// failureText is every way that an error gets into a text, and into a log.
func failureText(tb testing.TB, err error) []string {
	tb.Helper()

	var logged bytes.Buffer

	slog.New(slog.NewJSONHandler(&logged, nil)).Info("refused", "error", err)

	return append(printed(tb, err.Error()),
		fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err), logged.String())
}

// The errors and the logs of all failures of the other tests never have the values.
func TestNoSecretInErrorsOrLogs(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)

	for _, row := range append(tokenOddities(t, dep), statementFailures(t, dep)...) {
		err := row.run()
		if err == nil {
			t.Errorf("%s: no error", row.name)

			continue
		}

		lines := failureText(t, err)

		for _, secret := range row.secrets {
			// A value as short as this would also match by chance.
			if len(secret.Reveal()) > 20 {
				absent(t, lines, secret.Reveal())
			}
		}
	}
}

// A connection that fails tells both sides why, without a key.
func TestNoKeyInTheErrorsOfAConnection(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	served := serve(t, spiffe.WorkerAPIConfig(dep.Trust(t), spiffetest.Source(dep.Server(t))), nil)
	wrong := dep.Workload(t, workloadA)
	caller := client(t, spiffe.ClientConfig(dep.Trust(t), spiffetest.Source(wrong)))

	_, err := get(t, caller, served.url)
	if err == nil {
		t.Fatal("the server took a workload")
	}

	der, marshalErr := x509.MarshalPKCS8PrivateKey(wrong.PrivateKey)
	must(t, marshalErr)

	lines := append(failureText(t, err), served.logged(), fmt.Sprint(served.refused()))
	absent(t, lines, string(der), dep.request.Reveal())
}
