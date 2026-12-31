// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package handover_test

import (
	"bytes"
	"encoding/json/v2"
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
		HostKey:          handover.NewKey([]byte(unsaid)),
		GuestCertificate: []byte("guest"),
		Credentials: []handover.Credential{
			{Name: "github", Kind: "github-token", Token: handover.NewToken(madeUp)},
		},
		AllowPrivate: []netip.AddrPort{netip.MustParseAddrPort("10.0.0.1:80")},
		Inherited:    []byte("handles"),
	}
}

// What the supervisor writes is what the proxy reads.
func TestTheProxyReadsWhatTheSupervisorWrote(t *testing.T) {
	t.Parallel()

	var written bytes.Buffer

	err := document().Encode(&written)
	if err != nil {
		t.Fatal(err)
	}

	got, err := handover.Decode(&written)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, document()) || got.Credentials[0].Token.Reveal() != madeUp ||
		string(got.HostKey.Reveal()) != unsaid {
		t.Errorf("the document came out another one")
	}
}

// Safety: no way of printing a document, a token or a key gives a secret out.
func TestSecretsAreRedacted(t *testing.T) {
	t.Parallel()

	held := document()
	// A field that isn't exported gets no call of Format.
	hidden := struct{ inner handover.Document }{held}

	var logs bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&logs, nil))
	log.Info("made", "document", held, "token", held.Credentials[0].Token, "key", held.HostKey)
	slog.New(slog.NewTextHandler(&logs, nil)).Info("made", "document", held)

	marshaled, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		fmt.Fprintf(&logs, verb+" "+verb+" "+verb+" "+verb,
			held, held.Credentials[0].Token, held.HostKey, hidden)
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

// Safety: a document without what the proxy needs, or with more, is refused, and the error quotes nothing of it.
func TestDecodeRefuses(t *testing.T) {
	t.Parallel()

	var good bytes.Buffer

	err := document().Encode(&good)
	if err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{
		"nothing":            "",
		"a number for token": strings.Replace(good.String(), `"`+madeUp+`"`, "123456789", 1),
		"an unknown member":  strings.Replace(good.String(), `{`, `{"`+madeUp+`":1,`, 1),
		"no workload":        strings.Replace(good.String(), `"wl_1"`, `""`, 1),
		"no token":           strings.Replace(good.String(), `"`+madeUp+`"`, `""`, 1),
		"cut off":            good.String()[:len(good.String())/2],
	} {
		_, err := handover.Decode(strings.NewReader(text))
		if err == nil || strings.Contains(err.Error(), madeUp) ||
			strings.Contains(err.Error(), "123456789") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// The proxy reads one document, and doesn't wait for the end of its input.
func TestDecodeDoesNotWaitForTheEnd(t *testing.T) {
	t.Parallel()

	reader, writer := io.Pipe()

	t.Cleanup(func() { _ = writer.Close() })

	go func() { _ = document().Encode(writer) }()

	_, err := handover.Decode(reader)
	if err != nil {
		t.Fatal(err)
	}
}

// A workload without a model account has no server socket, and one with a model
// account has to have it.
func TestServerSocketIsForModelRequests(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		profile, socket string
		taken           bool
	}{
		"neither":                  {"", "", true},
		"a profile without socket": {"claude-code:main", "", false},
	} {
		held := document()
		held.LLMProfile, held.ServerSocket = row.profile, row.socket

		var written bytes.Buffer

		err := held.Encode(&written)
		if err != nil {
			t.Fatal(err)
		}

		_, err = handover.Decode(&written)
		if (err == nil) != row.taken {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
