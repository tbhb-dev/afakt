// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerkey_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktworker"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

var errFull = errors.New("the disk is full")

// The worker's program passes the module of secrets in as the store.
var _ workerkey.Store = (*afaktworker.Module)(nil)

// store is a worker's store on the fake of the module of secrets, which a server
// can share. It keeps what it got, so that a test can search for it.
type store struct {
	fake  *secretstest.Fake
	wrote [][]byte
	names []string
}

func newStore() *store {
	return &store{fake: secretstest.NewFake(0), wrote: nil, names: nil}
}

func (s *store) Write(ctx context.Context, name string, value []byte) error {
	s.wrote, s.names = append(s.wrote, bytes.Clone(value)), append(s.names, name)

	_, err := s.fake.Put(ctx, name, value)

	return err
}

func (s *store) Read(ctx context.Context, name string) ([]byte, error) {
	return s.fake.Get(ctx, name)
}

func (s *store) Delete(ctx context.Context, name string) error { return s.fake.Delete(ctx, name) }

// items returns the names in the store.
func (s *store) items(t *testing.T) []string {
	t.Helper()
	s.fake.Fail(nil)

	names, err := s.fake.List(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}

	return names
}

func folder(t *testing.T) workerrecord.Folder {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "worker")

	err := folders.PrepareDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}

	return workerrecord.Folder{Path: dir, Writer: atomicfile.Writer{Fail: nil}}
}

func join(t *testing.T, home workerrecord.Folder) {
	t.Helper()

	err := home.Write(workerrecord.Server{
		Address: "https://worker-api.example.com", TrustDomain: "prod.example.com",
		TrustBundle: jsontext.Value(`{"keys":[]}`), WorkerID: "made-up-worker",
	})
	if err != nil {
		t.Fatal(err)
	}
}

// files returns the names in the folder.
func files(t *testing.T, home workerrecord.Folder) []string {
	t.Helper()

	entries, err := os.ReadDir(home.Path)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

// signs checks that the key signs, and returns its public half.
func signs(t *testing.T, held spiffe.Key) *ecdsa.PublicKey {
	t.Helper()

	key, isSigner := held.Reveal().(crypto.Signer)
	if !isSigner {
		t.Fatal("no key")

		return nil
	}

	digest := sha256.Sum256([]byte("statement"))
	signature, err := key.Sign(rand.Reader, digest[:], crypto.SHA256)
	public, isECDSA := key.Public().(*ecdsa.PublicKey)

	if err != nil || !isECDSA || public.Curve != elliptic.P256() ||
		!ecdsa.VerifyASN1(public, digest[:], signature) {
		t.Fatalf("the key doesn't sign with ECDSA on P-256: %v", err)
	}

	return public
}

// onlyWithModes skips where a file can't have mode 0600, as on Windows, where a
// worker keeps no key in a file.
func onlyWithModes(t *testing.T) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "mode")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	if info.Mode().Perm() != 0o600 {
		t.Skip("files here have no mode 0600")
	}
}

// each runs a test with the key in the store and, where there are file modes, in a file.
func each(t *testing.T, test func(t *testing.T, inFile bool)) {
	t.Helper()

	t.Run("store", func(t *testing.T) {
		t.Parallel()
		test(t, false)
	})
	t.Run("file", func(t *testing.T) {
		t.Parallel()
		onlyWithModes(t)
		test(t, true)
	})
}

// The key is the same after a restart, is read once, and another one comes only
// after a delete.
func TestKeyStays(t *testing.T) {
	t.Parallel()

	each(t, func(t *testing.T, inFile bool) {
		t.Helper()

		ctx, home, kept := t.Context(), folder(t), newStore()
		keeper := workerkey.New(home, kept).KeepInFile(inFile)

		first, err := keeper.Key(ctx)
		if err != nil {
			t.Fatal(err)
		}

		join(t, home)

		again, err := workerkey.New(home, kept).KeepInFile(inFile).Key(ctx)
		if err != nil {
			t.Fatal(err)
		}

		public := signs(t, first)
		if !public.Equal(signs(t, again)) {
			t.Fatal("the key changed at a restart")
		}

		// A store that locks later doesn't matter.
		kept.fake.Fail(secrets.ErrSecretStoreLocked)

		cached, err := keeper.Key(ctx)
		if err != nil || !public.Equal(signs(t, cached)) {
			t.Fatalf("the key isn't in memory: %v", err)
		}

		kept.fake.Fail(nil)

		err = errors.Join(home.Remove(), keeper.Delete(ctx), keeper.Delete(ctx))
		if err != nil {
			t.Fatal(err)
		}

		if public.Equal(key(t, keeper)) {
			t.Fatal("the deleted key is still there")
		}

		checkPlace(t, home, kept, inFile)
	})
}

// checkPlace finds the key in its own place, and nothing in the other one.
func checkPlace(t *testing.T, home workerrecord.Folder, kept *store, inFile bool) {
	t.Helper()

	names, items := files(t, home), kept.items(t)

	if inFile {
		info, err := os.Lstat(filepath.Join(home.Path, "lasting.key"))
		if err != nil || info.Mode() != 0o600 || len(items) != 0 || len(kept.names) != 0 {
			t.Fatalf("the key in a file: %v, store %v, %v", info, items, err)
		}

		return
	}

	keyID, err := home.KeyID()
	if err != nil || !slices.Equal(items, []string{"afakt-worker/" + keyID}) ||
		!slices.Equal(names, []string{"server.json"}) {
		t.Fatalf("the key in the store: %v, folder %v, %v", items, names, err)
	}
}

// A worker signs its statement with the key, new or read again from its place, and
// the server's check takes it, at a join and at a renewal.
func TestKeySignsStatements(t *testing.T) {
	t.Parallel()

	domain, domainErr := spiffe.ParseTrustDomain("prod.example.com")
	token, tokenErr := spiffe.WorkerTokenID(domain, "made-up-token")
	worker, workerErr := spiffe.WorkerID(domain, "made-up-worker")

	err := errors.Join(domainErr, tokenErr, workerErr)
	if err != nil {
		t.Fatal(err)
	}

	each(t, func(t *testing.T, inFile bool) {
		t.Helper()

		home, kept := folder(t), newStore()

		made, err := workerkey.New(home, kept).KeepInFile(inFile).Key(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		// The server keeps this half from the join.
		registered := signs(t, made)

		join(t, home)

		read, err := workerkey.New(home, kept).KeepInFile(inFile).Key(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		for _, key := range []spiffe.Key{made, read} {
			checkJoinStatement(t, key, token, registered)
			checkRenewalStatement(t, key, worker, registered)
		}
	})
}

func checkJoinStatement(t *testing.T, key spiffe.Key, token spiffe.ID, public *ecdsa.PublicKey) {
	t.Helper()

	request, now := spiffe.NewSecret("made-up certificate request"), time.Now()

	statement, err := spiffe.SignStatement(key, token, request, now)
	if err != nil {
		t.Fatal(err)
	}

	err = spiffe.CheckJoinStatement(statement,
		spiffe.JoinToken{Subject: token, Expiry: now.Add(time.Hour), ID: "made-up"},
		public, request, now)
	if err != nil {
		t.Errorf("the server refuses the join: %v", err)
	}
}

func checkRenewalStatement(
	t *testing.T,
	key spiffe.Key,
	worker spiffe.ID,
	public *ecdsa.PublicKey,
) {
	t.Helper()

	request, now := spiffe.NewSecret("made-up certificate request"), time.Now()

	statement, err := spiffe.SignStatement(key, worker, request, now)
	if err != nil {
		t.Fatal(err)
	}

	lasting := func(spiffe.ID) (crypto.PublicKey, error) { return public, nil }
	authorization := spiffe.NewSecret("Bearer " + statement.Reveal())

	got, err := spiffe.CheckRenewalStatement(
		authorization,
		worker.TrustDomain(),
		lasting,
		request,
		now,
	)
	if err != nil || got != worker {
		t.Errorf("the server refuses the renewal: %v", err)
	}
}

// Two workers of one user don't share a key.
func TestTwoWorkers(t *testing.T) {
	t.Parallel()

	kept := newStore()

	one := key(t, workerkey.New(folder(t), kept).KeepInFile(false))
	two := key(t, workerkey.New(folder(t), kept).KeepInFile(false))

	if one.Equal(two) || len(kept.items(t)) != 2 {
		t.Fatal("two workers share a key")
	}
}

// failures are the ways that a store fails, and what a person reads about each.
func failures() map[string]struct {
	err    error
	advice string
} {
	return map[string]struct {
		err    error
		advice string
	}{
		"locked":      {secrets.ErrSecretStoreLocked, "unlock the store of secrets"},
		"refused":     {secrets.ErrSecretStoreDenied, "Always Allow"},
		"unanswered":  {secrets.ErrSecretStoreUnanswered, "without a desktop session"},
		"unavailable": {secrets.ErrSecretStoreUnavailable, "unavailable"},
		"no store":    {secrets.ErrNoSecretStore, "none for this system"},
	}
}

// A key that should be there and can't be read is an error that says which, and no
// new key, whether the worker has joined or not. No other place takes over.
func TestNoSecondKey(t *testing.T) {
	t.Parallel()

	for name, test := range failures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkNoSecondKey(t, false, test.err, test.advice)
			checkNoSecondKey(t, true, test.err, test.advice)
		})
	}
}

// checkNoSecondKey makes a key, fails the store with failure, and starts again.
func checkNoSecondKey(t *testing.T, joined bool, failure error, advice string) {
	t.Helper()

	home, kept := folder(t), newStore()
	made := key(t, workerkey.New(home, kept).KeepInFile(false))

	if joined {
		join(t, home)
	}

	kept.fake.Fail(failure)

	keeper := workerkey.New(home, kept).KeepInFile(false)
	got, err := keeper.Key(t.Context())
	refused(t, got, err, failure, advice)

	gone := keeper.Delete(t.Context())
	if !errors.Is(gone, failure) {
		t.Errorf("delete: %v", gone)
	}

	if len(kept.wrote) != 1 || len(kept.items(t)) != 1 ||
		slices.Contains(files(t, home), "lasting.key") {
		t.Fatalf("after a failure: %d writes, folder %v", len(kept.wrote), files(t, home))
	}

	if !made.Equal(key(t, keeper)) {
		t.Fatal("another key after the failure")
	}
}

func key(t *testing.T, keeper *workerkey.Keeper) *ecdsa.PublicKey {
	t.Helper()

	made, err := keeper.Key(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return signs(t, made)
}

func refused(t *testing.T, got spiffe.Key, err, want error, says string) {
	t.Helper()

	if got.Reveal() != nil || !errors.Is(err, want) || !strings.Contains(err.Error(), says) {
		t.Errorf("got a key: %t, %v; want %v that says %q", got.Reveal() != nil, err, want, says)
	}
}

func TestMissingKeyAfterAJoin(t *testing.T) {
	t.Parallel()

	each(t, func(t *testing.T, inFile bool) {
		t.Helper()

		home, kept := folder(t), newStore()
		join(t, home)

		got, err := workerkey.New(home, kept).KeepInFile(inFile).Key(t.Context())
		refused(t, got, err, workerkey.ErrKeyLost, "join again")

		if len(kept.wrote) != 0 || slices.Contains(files(t, home), "lasting.key") {
			t.Fatal("made a key for a worker that has joined")
		}
	})
}

// A broken key stays as it is.
func TestBrokenKey(t *testing.T) {
	t.Parallel()

	other, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	wrongCurve, err := x509.MarshalPKCS8PrivateKey(other)
	if err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string][]byte{
		"empty": {}, "garbage": []byte("made-up"), "another curve": wrongCurve,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			each(t, func(t *testing.T, inFile bool) {
				t.Helper()
				checkBroken(t, inFile, content)
			})
		})
	}
}

func checkBroken(t *testing.T, inFile bool, content []byte) {
	t.Helper()

	home, kept := folder(t), newStore()
	path := filepath.Join(home.Path, "lasting.key")

	keyID, err := home.KeyID()
	if err != nil {
		t.Fatal(err)
	}

	_, putErr := kept.fake.Put(t.Context(), "afakt-worker/"+keyID, content)

	err = errors.Join(putErr, os.WriteFile(path, content, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	got, err := workerkey.New(home, kept).KeepInFile(inFile).Key(t.Context())
	refused(t, got, err, workerkey.ErrKeyBroken, "P-256")

	if len(content) > 0 && err != nil {
		searchBytes(t, err.Error(), content)
	}

	stored, storedErr := kept.fake.Get(t.Context(), "afakt-worker/"+keyID)
	left, leftErr := os.ReadFile(filepath.Clean(path))

	if errors.Join(storedErr, leftErr) != nil || !bytes.Equal(stored, content) ||
		!bytes.Equal(left, content) || len(kept.wrote) != 0 {
		t.Error("a broken key changed")
	}
}

// With a broken record, the worker can't tell its key's name, so it makes none.
func TestBrokenRecord(t *testing.T) {
	t.Parallel()

	each(t, func(t *testing.T, inFile bool) {
		t.Helper()

		home, kept := folder(t), newStore()

		err := os.WriteFile(filepath.Join(home.Path, "server.json"), []byte("{"), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		keeper := workerkey.New(home, kept).KeepInFile(inFile)
		got, err := keeper.Key(t.Context())

		if got.Reveal() != nil || err == nil || !strings.Contains(err.Error(), "server.json") ||
			len(kept.wrote) != 0 || len(files(t, home)) != 1 {
			t.Fatalf("a broken record: %v, folder %v", err, files(t, home))
		}

		// Only the name of an item is in the record.
		deleted := keeper.Delete(t.Context())
		if (deleted == nil) != inFile {
			t.Fatalf("delete with a broken record: %v", deleted)
		}
	})
}

// A key that the store didn't take reaches no caller.
func TestKeyThatIsNotStored(t *testing.T) {
	t.Parallel()

	for name, test := range failures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			home, kept := folder(t), newStore()
			kept.fake.FailAfter(1, test.err) // The read works, and the write fails.
			keeper := workerkey.New(home, kept).KeepInFile(false)

			got, err := keeper.Key(t.Context())
			refused(t, got, err, test.err, test.advice)

			got, err = keeper.Key(t.Context())
			refused(t, got, err, test.err, test.advice)

			if len(kept.items(t)) != 0 || slices.Contains(files(t, home), "lasting.key") {
				t.Fatal("a failed store has a key")
			}

			// The next try writes the same key, because a late write can still
			// finish.
			made := key(t, keeper)

			last := kept.wrote[len(kept.wrote)-1]
			if !bytes.Equal(kept.wrote[0], last) {
				t.Fatal("a second new key")
			}

			stored := key(t, workerkey.New(home, kept).KeepInFile(false))
			if !made.Equal(stored) {
				t.Fatal("the key isn't the stored one")
			}
		})
	}
}

// A write without an answer can finish later. That key is then the worker's.
func TestLateWrite(t *testing.T) {
	t.Parallel()

	home, kept := folder(t), newStore()
	kept.fake.FailAfter(1, secrets.ErrSecretStoreUnanswered)
	keeper := workerkey.New(home, kept).KeepInFile(false)

	_, err := keeper.Key(t.Context())
	if err == nil {
		t.Fatal("a key from a write without an answer")
	}

	kept.fake.Fail(nil)

	_, err = kept.fake.Put(t.Context(), kept.names[0], kept.wrote[0])
	if err != nil {
		t.Fatal(err)
	}

	key(t, keeper)

	if len(kept.wrote) != 1 {
		t.Fatal("wrote over the late key")
	}
}

// A server of the same user can share the store. Its start keeps the worker's key.
func TestServerStartKeepsTheKey(t *testing.T) {
	t.Parallel()

	home, kept := folder(t), newStore()
	made := key(t, workerkey.New(home, kept).KeepInFile(false))
	orphan := secretstest.Key("made-up", 1)

	_, err := kept.fake.Put(t.Context(), orphan, []byte("made-up"))
	if err != nil {
		t.Fatal(err)
	}

	err = secretstest.Recover(t.Context(), kept.fake)
	if err != nil {
		t.Fatal(err)
	}

	if slices.Contains(kept.items(t), orphan) {
		t.Fatal("the server's start deleted nothing, so this shows nothing")
	}

	after := key(t, workerkey.New(home, kept).KeepInFile(false))
	if !made.Equal(after) || len(kept.wrote) != 1 {
		t.Fatal("the server's start deleted the worker's key")
	}
}

// A file that others can read, a link, and what isn't a file are errors with the
// path, and nothing writes through them.
func TestKeyFileThatIsNotPrivate(t *testing.T) {
	t.Parallel()
	onlyWithModes(t)

	other := func(t *testing.T) []byte {
		t.Helper()

		home := folder(t)
		key(t, workerkey.New(home, newStore()).KeepInFile(true))

		der, err := atomicfile.Read(filepath.Join(home.Path, "lasting.key"))
		if err != nil {
			t.Fatal(err)
		}

		return der
	}
	valid := other(t)

	for name, plant := range map[string]func(path, target string) error{
		"the group can read it": withMode(valid, 0o640),
		"all can write it":      withMode(valid, 0o602),
		"a link to a key": func(path, target string) error {
			return errors.Join(os.WriteFile(target, valid, 0o600), os.Symlink(target, path))
		},
		"a link to nothing": func(path, target string) error { return os.Symlink(target, path) },
		"a folder":          func(path, _ string) error { return os.Mkdir(path, 0o700) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			home := folder(t)
			path, target := filepath.Join(
				home.Path,
				"lasting.key",
			), filepath.Join(
				home.Path,
				"target",
			)

			err := plant(path, target)
			if err != nil {
				t.Fatal(err)
			}

			before, beforeErr := os.ReadFile(filepath.Clean(target))
			got, err := workerkey.New(home, newStore()).KeepInFile(true).Key(t.Context())

			if got.Reveal() != nil || err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("got a key: %t, %v", got.Reveal() != nil, err)
			}

			after, afterErr := os.ReadFile(filepath.Clean(target))
			if !bytes.Equal(before, after) || errors.Is(beforeErr, fs.ErrNotExist) !=
				errors.Is(afterErr, fs.ErrNotExist) {
				t.Error("something wrote through the link")
			}
		})
	}
}

// withMode plants a key in a file with this mode.
func withMode(valid []byte, mode fs.FileMode) func(path, target string) error {
	return func(path, _ string) error {
		return errors.Join(os.WriteFile(path, valid, 0o600), os.Chmod(path, mode))
	}
}

// The program can stop at each step of the write. The next start then has no key,
// or all of it.
func TestStopAtEachStep(t *testing.T) {
	t.Parallel()
	onlyWithModes(t)

	home := folder(t)

	var stops []string

	home.Writer.Fail = func(step atomicfile.Step, path string) error {
		if filepath.Base(path) != "lasting.key" {
			return nil
		}

		stops = append(stops, copyFolder(t, home.Path, false))
		if step == atomicfile.Sync {
			stops = append(stops, copyFolder(t, home.Path, true))
		}

		return nil
	}

	made := key(t, workerkey.New(home, newStore()).KeepInFile(true))

	if len(stops) != 5 {
		t.Fatalf("%d places to stop at, want 5", len(stops))
	}

	whole := 0

	for stop, stopped := range stops {
		next := workerrecord.Folder{Path: stopped, Writer: atomicfile.Writer{Fail: nil}}

		if slices.Contains(files(t, next), "lasting.key") {
			whole++

			if !made.Equal(key(t, workerkey.New(next, newStore()).KeepInFile(true))) {
				t.Errorf("stop %d left another key", stop)
			}

			continue
		}

		if made.Equal(key(t, workerkey.New(next, newStore()).KeepInFile(true))) {
			t.Errorf("stop %d has the key without its file", stop)
		}
	}

	if whole != 1 {
		t.Errorf("the key was whole at %d stops, want only after the rename", whole)
	}
}

func copyFolder(t *testing.T, dir string, half bool) string {
	t.Helper()

	copied := t.TempDir()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		data, err := atomicfile.Read(filepath.Join(dir, entry.Name()))
		if half && data != nil && strings.HasPrefix(entry.Name(), ".new-") {
			data = data[:len(data)/2]
		}

		err = errors.Join(err, os.WriteFile(filepath.Join(copied, entry.Name()), data, 0o600))
		if err != nil {
			t.Fatal(err)
		}
	}

	return copied
}

// A failed step of the write leaves no file, so no later start takes a key that
// may not last.
func TestFailedWrite(t *testing.T) {
	t.Parallel()
	onlyWithModes(t)

	for _, step := range []atomicfile.Step{
		atomicfile.Write, atomicfile.Sync, atomicfile.Rename, atomicfile.SyncFolder,
	} {
		t.Run(string(step), func(t *testing.T) {
			t.Parallel()

			home := folder(t)
			home.Writer.Fail = func(at atomicfile.Step, _ string) error {
				if at == step {
					return errFull
				}

				return nil
			}

			got, err := workerkey.New(home, newStore()).KeepInFile(true).Key(t.Context())
			refused(t, got, err, errFull, "store the worker's lasting key")

			if left := files(t, home); len(left) != 0 {
				t.Errorf("left %v", left)
			}
		})
	}
}

func TestMissingFolder(t *testing.T) {
	t.Parallel()

	each(t, func(t *testing.T, inFile bool) {
		t.Helper()

		home, kept := folder(t), newStore()
		home.Path = filepath.Join(home.Path, "no")

		got, err := workerkey.New(home, kept).KeepInFile(inFile).Key(t.Context())
		if got.Reveal() != nil || err == nil || len(kept.wrote) != 0 {
			t.Fatalf("a missing folder: %v", err)
		}
	})
}

// The key never prints, and no error or log of a failure has it.
func TestKeyIsNotInText(t *testing.T) {
	t.Parallel()

	home, kept := folder(t), newStore()

	var printed bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&printed, nil))
	note := func(keeper *workerkey.Keeper) {
		got, err := keeper.Key(t.Context())
		gone := keeper.Delete(t.Context())
		logger.Info("key", "error", err, "key", got, "keeper", keeper, "delete", gone)
		fmt.Fprintln(&printed, err, gone)
		printAll(t, &printed, got, keeper)
	}

	for _, test := range failures() {
		// The read works, and the write fails, so the keeper holds a new key.
		kept.fake.FailAfter(1, test.err)
		keeper := workerkey.New(home, kept).KeepInFile(false)
		note(keeper)
		printAll(t, &printed, keeper)
		kept.fake.Fail(test.err)
		note(keeper)
	}

	kept.fake.Fail(nil)

	keeper := workerkey.New(home, kept).KeepInFile(false)

	made, err := keeper.Key(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	logger.Info("key", "key", made, "held", struct{ hidden spiffe.Key }{made})
	printAll(t, &printed, made, struct{ Key, hidden spiffe.Key }{made, made}, keeper)

	for _, der := range kept.wrote {
		search(t, printed.String(), der)
	}

	if !strings.Contains(printed.String(), `"key":"[secret]"`) || fmt.Sprint(made) != "[secret]" {
		t.Error("the key doesn't print as [secret]")
	}
}

func printAll(t *testing.T, printed *bytes.Buffer, values ...any) {
	t.Helper()

	for _, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x", "%p", "%t"} {
			fmt.Fprintf(printed, verb+"\n", value)
		}

		encoded, err := json.Marshal(value)
		// A struct without a field to show has nothing to leak.
		if err == nil {
			printed.Write(encoded)
		}
	}
}

// search looks for a key in each form that could reach text.
func search(t *testing.T, text string, der []byte) {
	t.Helper()

	decoded, err := x509.ParsePKCS8PrivateKey(der)

	private, isECDSA := decoded.(*ecdsa.PrivateKey)
	if err != nil || !isECDSA {
		t.Fatal("not a key", err)
	}

	scalar, err := private.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	// fmt prints an ecdsa.PrivateKey's secret number in digits.
	number := new(big.Int).SetBytes(scalar)

	for _, form := range []string{number.String(), number.Text(16)} {
		if strings.Contains(text, form) {
			t.Errorf("the key is in the text as %.12q…", form)
		}
	}

	searchBytes(t, text, der)
	searchBytes(t, text, scalar)
}

func searchBytes(t *testing.T, text string, secret []byte) {
	t.Helper()

	for _, form := range []string{
		string(secret), hex.EncodeToString(secret),
		base64.StdEncoding.EncodeToString(secret),
		base64.RawURLEncoding.EncodeToString(secret),
		strings.Trim(fmt.Sprintf("%d", secret), "[]"),
	} {
		if strings.Contains(text, form) {
			t.Errorf("the secret is in the text as %.12q…", form)
		}
	}
}
