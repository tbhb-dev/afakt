// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What must never happen to af's sign-in.

package afstate_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files/filestest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// 20 readers at once, while daily sign-ins replace the file: each read has a whole
// file and a certificate for its key.
func TestReadersDuringSignIns(t *testing.T) {
	t.Parallel()

	for name, inFile := range places() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkReaders(t, inFile)
		})
	}
}

func checkReaders(t *testing.T, inFile bool) {
	t.Helper()

	const readers, signIns = 20, 30

	desk := newComputer(t)
	desk.state.System(inFile)

	_, err := desk.signs(t, false, 1)
	must(t, err)

	var (
		group sync.WaitGroup
		done  atomic.Bool
		reads atomic.Int64
	)

	for range readers {
		group.Go(func() {
			for !done.Load() {
				reads.Add(1)

				err := desk.pair(t.Context())
				if err != nil {
					t.Error(err)

					return
				}
			}
		})
	}

	for range signIns {
		_, err = desk.signs(t, false, 1)
		if err != nil {
			t.Error(err)
		}
	}

	done.Store(true)
	group.Wait()

	if reads.Load() < readers {
		t.Errorf("%d reads", reads.Load())
	}
}

// pair loads the sign-in, and checks for itself that its certificate fits the key.
func (c computer) pair(ctx context.Context) error {
	signIn, key, err := c.state.Load(ctx)
	if err != nil {
		return err
	}

	party, errParty := spiffe.AFID(c.authority.Domain, signIn.ClientID)
	bundle, errBundle := spiffe.ParseBundle(c.authority.Domain, signIn.TrustBundle)
	_, errFit := spiffe.Issued(signIn.Certificate, bundle, party, key)

	return errors.Join(errParty, errBundle, errFit)
}

// First sign-ins at the same moment make one key.
func TestFirstSignInsMakeOneKey(t *testing.T) {
	t.Parallel()

	for name, inFile := range places() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkOneKey(t, inFile)
		})
	}
}

func checkOneKey(t *testing.T, inFile bool) {
	t.Helper()

	const callers = 8

	desk := newComputer(t)
	desk.state.System(inFile)

	var (
		group sync.WaitGroup
		lock  sync.Mutex
		keys  = map[string]int{}
		made  atomic.Int64
	)

	start := make(chan struct{})
	answer := desk.answer(t, 1)
	exchange := func(
		ctx context.Context, key spiffe.Key, fresh bool,
	) (identity.LocalSignIn, error) {
		if fresh {
			made.Add(1)
		}

		lock.Lock()
		defer lock.Unlock()

		keys[string(der(t, key))]++

		return answer(ctx, key, fresh)
	}

	for range callers {
		group.Go(func() {
			<-start

			err := desk.state.SignIn(t.Context(), false, exchange)
			if err != nil {
				t.Error(err)
			}
		})
	}

	close(start)
	group.Wait()

	if len(keys) != 1 || made.Load() != 1 {
		t.Errorf("%d keys, %d of them called new", len(keys), made.Load())
	}
}

// A sign-in holds the lock until its answer is saved. Another writer waits for it,
// and only until its context ends.
func TestWritersWaitForTheLock(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	answer := desk.answer(t, 1)

	err := desk.state.SignIn(t.Context(), true,
		func(ctx context.Context, key spiffe.Key, fresh bool) (identity.LocalSignIn, error) {
			waiting, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
			defer cancel()

			second := desk.state.SignIn(waiting, true,
				func(context.Context, spiffe.Key, bool) (identity.LocalSignIn, error) {
					t.Error("two sign-ins at once")

					return identity.LocalSignIn{}, errAnswer
				})
			_, _, signOut := desk.state.SignOut(waiting, nil)

			if !errors.Is(second, context.DeadlineExceeded) ||
				!errors.Is(signOut, context.DeadlineExceeded) {
				t.Error(second, signOut)
			}

			return answer(ctx, key, fresh)
		})
	must(t, err)

	if !desk.has("signin.json") || !desk.has("af.key") {
		t.Error("the waiting sign-out deleted the sign-in")
	}
}

// No error, log line or printed form has the private key.
func TestNoKeyInText(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	desk.state.System(false)

	var stored []byte

	answer := desk.answer(t, 1)
	errSignIn := desk.state.SignIn(t.Context(), false,
		func(ctx context.Context, key spiffe.Key, fresh bool) (identity.LocalSignIn, error) {
			stored = der(t, key)

			return answer(ctx, key, fresh)
		})
	must(t, errSignIn)

	var text strings.Builder

	signIn, key, err := desk.state.Load(t.Context())
	must(t, err)
	fmt.Fprintf(&text, "%v %+v %#v %s %v %+v %#v\n",
		desk.state, desk.state, desk.state, desk.state, key, signIn, key)

	// An answer whose certificate is for another key fails after the key is read.
	other, _ := spiffetest.NewKey(t)
	errFit := desk.state.SignIn(t.Context(), false,
		func(context.Context, spiffe.Key, bool) (identity.LocalSignIn, error) {
			return desk.signIn(t, other, 1), nil
		})
	fmt.Fprintf(&text, "%v %+v %#v\n", errFit, errFit, errFit)

	log := slog.New(slog.NewTextHandler(&text, nil))
	logJSON := slog.New(slog.NewJSONHandler(&text, nil))

	for _, cause := range []error{secret.ErrLocked, secret.ErrUnavailable, nil} {
		desk.store.fails["get"] = cause
		desk.store.fails["delete"] = secret.ErrDenied

		if cause == nil {
			desk.store.items[item] = append([]byte("x"), stored...)
		}

		_, _, errLoad := desk.state.Load(t.Context())
		_, errAgain := desk.signs(t, false, 1)
		_, _, errOut := desk.state.SignOut(t.Context(), nil)

		for _, failure := range []error{errLoad, errAgain, errOut} {
			fmt.Fprintf(&text, "%v %+v %#v\n", failure, failure, failure)
			log.Info("failed", "error", failure, "state", desk.state, "key", key)
			logJSON.Info("failed", "error", failure, "state", desk.state, "key", key)
		}
	}

	for form, private := range forms(t, stored, key) {
		if strings.Contains(text.String(), private) {
			t.Errorf("the key is in the text as %s", form)
		}
	}
}

// A key that can't be read stays, and no new key or place takes over.
func TestSignInKeepsAKey(t *testing.T) {
	t.Parallel()

	for _, failure := range []struct{ cause, code error }{
		{cause: secret.ErrLocked, code: identity.ErrKeychainLocked},
		{cause: secret.ErrDenied, code: identity.ErrKeychainDenied},
		{cause: secret.ErrNoStore, code: identity.ErrNoLocalKeyStore},
		{cause: secret.ErrUnavailable, code: secret.ErrUnavailable},
		{cause: nil, code: identity.ErrKeyUnreadable},
	} {
		desk := newComputer(t)
		_, der := desk.save(t, false)

		if failure.cause == nil {
			desk.store.items[item] = []byte("made-up broken key")
			der = desk.store.items[item]
		}

		desk.store.fails["get"] = failure.cause

		made, err := desk.signs(t, false, 1)
		if !errors.Is(err, failure.code) || made || desk.has("af.key") ||
			!bytes.Equal(desk.store.items[item], der) {
			t.Errorf("%v: %v", failure.cause, err)
		}
	}
}

// Nothing writes into a folder that others can open, or inside a workload.
func TestSignInRefusesTheComputer(t *testing.T) {
	t.Parallel()

	open := newComputer(t)
	open.write(t, "unrelated", nil)
	filestest.LetOthersRead(t, open.folder)

	_, err := open.signs(t, true, 1)
	// Windows closes the folder instead of refusing it: its own test checks that.
	if !errors.Is(files.CheckOwnedDir(open.folder), errors.ErrUnsupported) &&
		(!errors.Is(err, os.ErrPermission) || open.has("af.key")) {
		t.Error(err)
	}

	inside := newComputer(t)
	inside.state.Inside(t.TempDir())

	_, errIn := inside.signs(t, false, 1)
	_, _, errOut := inside.state.SignOut(t.Context(), nil)
	_, errFolder := os.Stat(inside.folder)

	if !errors.Is(errIn, identity.ErrInWorkload) || !errors.Is(errOut, identity.ErrInWorkload) ||
		!errors.Is(errFolder, fs.ErrNotExist) || len(inside.store.called()) != 0 {
		t.Error(errIn, errOut, errFolder)
	}
}

// forms returns the ways in which a private key could show in a text.
func forms(t *testing.T, stored []byte, key spiffe.Key) map[string]string {
	t.Helper()

	private, isECDSA := key.Reveal().(*ecdsa.PrivateKey)
	if !isECDSA {
		t.Fatal("not a key of ECDSA")
	}

	scalar, err := private.Bytes()
	must(t, err)

	// A P-256 key in PKCS #8 has its private number at these bytes.
	if len(stored) < 68 {
		t.Fatal("the stored key is too short")

		return nil // For the nil analyzer.
	}

	middle := stored[36:68]
	inner := func(text string) string { return strings.Trim(text, "[]byte{}") }

	return map[string]string{
		"bytes":           string(middle),
		"decimal bytes":   inner(fmt.Sprintf("%v", middle)),
		"Go bytes":        inner(fmt.Sprintf("%#v", middle)),
		"hex":             hex.EncodeToString(middle),
		"base64":          base64.StdEncoding.EncodeToString(stored[36:66]),
		"a number":        new(big.Int).SetBytes(scalar).String(),
		"a number in hex": new(big.Int).SetBytes(scalar).Text(16),
	}
}
