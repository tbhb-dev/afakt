// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package handover_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

const (
	madeUp = "a-made-up-value"
	unsaid = "made-up-key-bytes"
)

func document() handover.Document {
	return handover.Document{
		WorkloadID:   "wl_1",
		LLMProfile:   "claude-code:main",
		ServerSocket: "/run/link.sock",
		HostCertificate: []byte(
			"host",
		),
		HostKey:            handover.NewKey([]byte(unsaid)),
		AllowPrivate:       []netip.AddrPort{netip.MustParseAddrPort("192.0.2.1:80")},
		NameServers:        []netip.AddrPort{netip.MustParseAddrPort("[2001:db8::1]:53")},
		SandboxNameServers: []netip.Addr{netip.MustParseAddr("198.51.100.1")},
		Networks:           []netip.Prefix{netip.MustParsePrefix("203.0.113.7/24")},
		Inherited:          []byte("handles"),
	}
}

func values() handover.Values {
	return handover.Values{Credentials: []handover.Credential{
		{Name: "github", Kind: "github-token", Token: handover.NewToken(madeUp)},
	}}
}

// handedOver is what the supervisor writes to the proxy, one document after the other.
func handedOver(t *testing.T, given handover.Values) string {
	t.Helper()

	var sent bytes.Buffer

	err := errors.Join(document().Encode(&sent), given.Encode(&sent))
	if err != nil {
		t.Fatal(err)
	}

	return sent.String()
}

// read is what the proxy makes of text.
func read(text string) (handover.Document, handover.Values, error) {
	reader := handover.NewReader(strings.NewReader(text))

	made, err := reader.Document()
	if err != nil {
		return made, handover.Values{}, err
	}

	got, err := reader.Values()

	return made, got, err
}

// What the supervisor writes is what the proxy reads.
func TestTheProxyReadsWhatTheSupervisorWrote(t *testing.T) {
	t.Parallel()

	got, given, err := read(handedOver(t, values()))
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, document()) || !reflect.DeepEqual(given, values()) ||
		given.Credentials[0].Token.Reveal() != madeUp || string(got.HostKey.Reveal()) != unsaid {
		t.Errorf("the handover came out another one")
	}

	_, given, err = read(handedOver(t, handover.Values{Credentials: nil}))
	if err != nil || len(given.Credentials) != 0 {
		t.Errorf("without a credential: got %v", err)
	}
}

// Safety: the document that the proxy gets before it's shut in has no value of a credential.
func TestTheDocumentHasNoCredential(t *testing.T) {
	t.Parallel()

	var sent bytes.Buffer

	err := document().Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(sent.String(), "credential") {
		t.Errorf("the document has credentials: %s", sent.String())
	}
}

// Safety: no way of printing a document, a token or a key gives a secret out.
func TestSecretsAreRedacted(t *testing.T) {
	t.Parallel()

	held, given := document(), values()
	// A field that isn't exported gets no call of Format.
	hidden := struct{ inner handover.Document }{held}

	var logs bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&logs, nil))
	log.Info("made", "document", held, "token", given.Credentials[0].Token, "key", held.HostKey)
	slog.New(slog.NewTextHandler(&logs, nil)).Info("made", "document", held, "values", given)

	marshaled, err := json.Marshal([]any{held, given})
	if err != nil {
		t.Fatal(err)
	}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		fmt.Fprintf(&logs, verb+" "+verb+" "+verb+" "+verb,
			held, given.Credentials[0].Token, held.HostKey, hidden)
		fmt.Fprintf(&logs, verb+" "+verb, given, struct{ inner handover.Values }{given})
	}

	_, _ = logs.Write(marshaled)

	for _, form := range []string{
		madeUp, unsaid, fmt.Sprintf("%x", madeUp), fmt.Sprintf("%x", unsaid), fmt.Sprintf("%d", []byte(unsaid)),
	} {
		if strings.Contains(logs.String(), form) {
			t.Errorf("a secret is in what was printed, as %q", form)
		}
	}
}

// Safety: a handover without what the proxy needs, or with more, is refused, and the error quotes nothing of it.
func TestTheReaderRefuses(t *testing.T) {
	t.Parallel()

	good := handedOver(t, values())
	first, second, _ := strings.Cut(good, "}{")
	first, second = first+"}", "{"+second

	for name, text := range map[string]string{
		"nothing":            "",
		"a number for token": strings.Replace(good, `"`+madeUp+`"`, "123456789", 1),
		"an unknown member":  strings.Replace(good, `{`, `{"`+madeUp+`":1,`, 1),
		"no workload":        strings.Replace(good, `"wl_1"`, `""`, 1),
		// Without the host's networks, the workload could reach the host.
		"no networks":      strings.Replace(good, `["203.0.113.7/24"]`, `[]`, 1),
		"no values":        first,
		"an unknown value": first + strings.Replace(second, `{`, `{"`+madeUp+`":1,`, 1),
		"no token":         strings.Replace(good, `"`+madeUp+`"`, `""`, 1),
		"cut off":          good[:len(good)/2],
		"cut off values":   good[:len(good)-2],
	} {
		_, _, err := read(text)
		if err == nil || strings.Contains(err.Error(), madeUp) ||
			strings.Contains(err.Error(), "123456789") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// The proxy reads each document without waiting for what comes after it: the values come only once it has said that
// it's shut in.
func TestTheReaderDoesNotWaitForWhatComesNext(t *testing.T) {
	t.Parallel()

	from, writer := io.Pipe()

	t.Cleanup(func() { _ = writer.Close() })

	reader := handover.NewReader(from)

	for _, one := range []struct {
		name  string
		write func() error
		read  func() error
	}{
		{
			"the document",
			func() error { return document().Encode(writer) },
			func() error {
				_, err := reader.Document()

				return err
			},
		},
		{
			"the values",
			func() error { return values().Encode(writer) },
			func() error {
				_, err := reader.Values()

				return err
			},
		},
	} {
		wrote := make(chan error, 1)

		go func() { wrote <- one.write() }()

		err := errors.Join(one.read(), <-wrote)
		if err != nil {
			t.Errorf("%s: %v", one.name, err)
		}
	}
}
