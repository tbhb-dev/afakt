// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// databaseFiles are the bytes of the database, with what waits beside it to be written.
// At least one file has to contain written, so a search over the result isn't empty.
func databaseFiles(t *testing.T, path string, written []byte) [][]byte {
	t.Helper()

	names, err := filepath.Glob(path + "*")
	if err != nil || len(names) == 0 {
		t.Fatal("no database:", err)
	}

	files := make([][]byte, 0, len(names))
	found := false

	for _, name := range names {
		content, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatal(err)
		}

		found = found || contains(content, written)
		files = append(files, content)
	}

	if !found {
		t.Fatal("the database files have none of the written bytes")
	}

	return files
}

// forms are the ways in which a text could have a secret.
func forms(secret []byte) [][]byte {
	raws := [][]byte{secret}

	if block, _ := pem.Decode(secret); block != nil {
		raws = append(raws, block.Bytes, []byte(strings.Split(string(secret), "\n")[1]))
		raws = append(raws, numbers(block.Bytes)...)
	}

	all := slices.Clone(raws)

	for _, raw := range raws {
		all = append(all,
			[]byte(base64.StdEncoding.EncodeToString(raw)),
			[]byte(base64.RawURLEncoding.EncodeToString(raw)),
			[]byte(hex.EncodeToString(raw)),
			[]byte(strings.Trim(fmt.Sprintf("%d", raw), "[]")),
		)
	}

	return all
}

// numbers are the secret number of a key, as bytes and as fmt prints it.
func numbers(der []byte) [][]byte {
	key, err := x509.ParseECPrivateKey(der)
	if err != nil {
		return nil // Not a key, such as a certificate request.
	}

	number, err := key.Bytes()
	if err != nil {
		return nil
	}

	return [][]byte{number, []byte(new(big.Int).SetBytes(number).String())}
}

// written is each form of a value in text.
func written(t *testing.T, value any) string {
	t.Helper()

	var out bytes.Buffer

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%p"} {
		fmt.Fprintf(&out, verb+"\n", value)
	}

	slog.New(slog.NewTextHandler(&out, nil)).Info("value", "value", value)
	slog.New(slog.NewJSONHandler(&out, nil)).Info("value", "value", value)

	// What can't be JSON writes nothing, which is fine here.
	encoded, err := json.Marshal(value)
	if err == nil {
		out.Write(encoded)
	}

	return out.String()
}

// failureErrors breaks the authority in each way and returns what it says, and each key
// that a test put into a store in place of the authority's. The keys that these servers
// make are in made too.
func failureErrors(t *testing.T, made recorder) ([]error, []secrets.Bytes) {
	t.Helper()

	ctx := t.Context()

	var (
		errs   []error
		placed []secrets.Bytes
	)

	for _, failure := range failures() {
		broken := newServer(t)
		broken.pki = made
		broken.start(t)
		failure.destroy(t, broken)

		// A store that the test made fail gives nothing. A value without PEM is no key.
		value, err := broken.keys.Get(ctx, keyItem)
		if block, _ := pem.Decode(value); err == nil && block != nil {
			placed = append(placed, secrets.NewBytes(value))
		}

		errs = append(errs, broken.issuer().Start(ctx))
	}

	halfway := newServer(t)
	halfway.pki = made
	halfway.records.insert = errCrash
	errs = append(errs, halfway.issuer().Start(ctx))

	halfway.domain, halfway.records.insert = otherDomain, nil
	halfway.start(t)

	halfway.domain = trustDomain

	return append(errs, halfway.issuer().Start(ctx)), placed
}

// callErrors are the failures of the calls of a running authority.
func callErrors(
	t *testing.T, server *server, issuer *app.Issuer, asked secrets.Bytes,
	serving *x509.Certificate,
) []error {
	t.Helper()

	ctx := t.Context()

	_, badID := issuer.WorkerCertificate(ctx, "a/b", asked)
	_, badRequest := issuer.WorkloadCertificate(
		t.Context(), workload, secrets.NewBytes(bytes.ToLower(asked.Reveal())),
	)

	server.records.list, server.records.read = errCrash, errCrash
	_, unlisted := issuer.WorkerCertificate(ctx, worker, asked)
	unread := issuer.CheckWorkerCertificate(ctx, worker, serving)

	_, badToken := issuer.WorkloadToken(t.Context(), wanted("made-up", 0, "made-up", noZeroTime))

	return []error{badID, badRequest, unlisted, unread, badToken}
}

// tokenKeyErrors brings out each warning and error about a token key.
func tokenKeyErrors(t *testing.T, server *server) []error {
	t.Helper()

	issuer := server.start(t)
	lost := tokenItem + server.signs(t, issuer)

	// The store's key isn't the row's, and then the store has none. The recorder makes the
	// other one, so that the search has it too.
	other, err := server.pki.NewKey()
	if err == nil {
		err = server.keys.Delete(t.Context(), lost)
	}

	if err == nil {
		_, err = server.keys.Put(t.Context(), lost, other.Reveal())
	}

	if err != nil {
		t.Fatal(err)
	}

	server.advance(time.Second)

	issuer = server.start(t)

	err = server.keys.Delete(t.Context(), tokenItem+server.signs(t, issuer))
	if err != nil {
		t.Fatal(err)
	}

	server.advance(time.Second)

	issuer = server.start(t)

	// Nothing of an old key goes away.
	server.keys.kept, server.records.keyDelete = errCrash, errCrash
	server.advance(day)
	server.signs(t, issuer)
	server.advance(identity.TokenKeyGrace)
	server.signs(t, issuer)

	server.records.keyInsert = errCrash
	server.advance(2 * day)

	_, late := issuer.JoinToken(t.Context(), "t")

	server.lock.err = ownership.ErrServerLockLost
	_, locked := issuer.JoinToken(t.Context(), "t")

	server.repair()

	server.records.keyFetch = errCrash
	unread := server.issuer().Start(t.Context())
	server.records.keyFetch = nil

	server.keys.FailAfter(1, secrets.ErrSecretStoreLocked)
	shut := server.issuer().Start(t.Context())
	server.keys.Fail(nil)
	server.advance(time.Minute)

	return []error{late, locked, unread, shut}
}

// inText is what errors and values look like in text and in logs.
func inText(t *testing.T, errs []error, values ...any) []byte {
	t.Helper()

	var text bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&text, nil))

	for _, err := range errs {
		if err == nil {
			t.Error("a failure without an error")
		}

		log.Error("identity", "error", err)
		text.WriteString(written(t, err))
	}

	for _, value := range values {
		text.WriteString(written(t, value))
	}

	return text.Bytes()
}

// secrets are the real values to search for: these, the authority's key, and each key that
// any server of the test made.
func (s *server) secrets(t *testing.T, given ...secrets.Bytes) [][]byte {
	t.Helper()

	const fewest = 4 // Two token keys, the authority's, and the server's.

	if len(*s.pki.made) < fewest {
		t.Fatalf("%d keys to search for", len(*s.pki.made))
	}

	all := slices.Concat(given, *s.pki.made, []secrets.Bytes{secrets.NewBytes(s.keys.value(t))})
	values := make([][]byte, 0, len(all))

	for _, one := range all {
		values = append(values, one.Reveal())
	}

	return values
}

// search fails the test for each secret that one of the texts has.
func search(t *testing.T, where string, text []byte, secretValues [][]byte) {
	t.Helper()

	for index, secret := range secretValues {
		if contains(text, forms(secret)...) {
			t.Errorf("secret %d is in %s", index, where)
		}
	}
}

// No key, token or request shows in a printed value, a log, an error or the database.
func TestSecretsStayOutOfText(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	ctx := t.Context()
	asked := plainRequest(t)

	_, err := issuer.WorkerCertificate(ctx, worker, asked)
	if err != nil {
		t.Fatal(err)
	}

	serving, err := issuer.ServerCertificate(t.Context())
	serving = must(t, serving, err)

	join, err := issuer.JoinToken(t.Context(), "t")
	if err != nil {
		t.Fatal(err)
	}

	server.advance(25 * time.Hour) // A second token key.

	token, err := issuer.WorkloadToken(t.Context(),
		wanted(workload, 1, identity.AudienceAPI, noZeroTime))
	if err != nil {
		t.Fatal(err)
	}

	errs, placed := failureErrors(t, server.pki)
	errs = append(errs, callErrors(t, server, issuer, asked, serving.Leaf)...)
	errs = append(errs, tokenKeyErrors(t, server)...)
	issuer = server.start(t)
	text := inText(t, errs,
		join, &join, token, asked, issuer, *serving, serving, serving.PrivateKey,
		struct{ Key any }{serving.PrivateKey},
		*server.pki.made, struct{ Token identity.Token }{token})
	secretValues := server.secrets(t, slices.Concat(
		placed, []secrets.Bytes{join.Value, token.Value, asked},
	)...)

	search(t, "the text", text, secretValues)
	search(t, "the server's log", server.log.Bytes(), secretValues)

	for _, warning := range []string{
		"another key than the token key", "has no private key", "the token key didn't change",
		"can't delete old token keys", "can't delete an old token key's row",
	} {
		if !strings.Contains(server.log.String(), warning) {
			t.Errorf("the log has no %q", warning)
		}
	}

	for _, file := range databaseFiles(t, server.path, server.authority(t).Raw) {
		search(t, "the database", file, secretValues)
	}

	// Of all these, the store has two: the authority's key and the one that signs.
	server.storeHasSigningKey(t, issuer)
}
