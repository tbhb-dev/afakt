// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate/afstatetest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

var errAnswer = errors.New("made-up failure")

// signs runs a sign-in, and says if the key was new.
func (c computer) signs(t *testing.T, wantFile bool, sequence uint64) (bool, error) {
	t.Helper()

	var made bool

	err := c.state.SignIn(t.Context(), wantFile,
		func(_ context.Context, key spiffe.Key, fresh bool) (identity.LocalSignIn, error) {
			made = fresh

			return c.signIn(t, key, sequence), nil
		})

	return made, err
}

// unanswered is the server's part of a sign-in that gets interrupted.
func unanswered(context.Context, spiffe.Key, bool) (identity.LocalSignIn, error) {
	var none identity.LocalSignIn

	return none, errAnswer
}

// has says if the folder has the file.
func (c computer) has(name string) bool {
	_, err := os.Stat(c.path(name))

	return !errors.Is(err, fs.ErrNotExist)
}

func TestStoreExercise(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	desk.state.System(false)
	afstatetest.Run(t, desk.state)
}

// The first sign-in makes a key, a later one keeps it, and a sign-out leaves none.
func TestSignInAndOut(t *testing.T) {
	t.Parallel()

	for name, inFile := range places() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkSignInAndOut(t, inFile)
		})
	}
}

func checkSignInAndOut(t *testing.T, inFile bool) {
	t.Helper()

	desk := newComputer(t)
	desk.state.System(inFile)

	first, errFirst := desk.signs(t, false, 1)
	_, key, errKey := desk.state.Load(t.Context())
	second, errSecond := desk.signs(t, false, 1)
	signIn, again, errAgain := desk.state.Load(t.Context())
	must(t, errors.Join(errFirst, errKey, errSecond, errAgain))

	if !first || second || signIn.KeyInFile != inFile || desk.has("af.key") != inFile ||
		desk.has("signin.store") == inFile || (len(desk.store.items) == 0) != inFile ||
		!reflect.DeepEqual(key.Reveal(), again.Reveal()) {
		t.Errorf("made %t then %t, %+v", first, second, signIn)
	}

	checkPrivate(t, desk, inFile)
	checkSignOut(t, desk, key)
}

// checkPrivate checks that only this account can read the folder and the key's file.
func checkPrivate(t *testing.T, desk computer, inFile bool) {
	t.Helper()

	folder := files.CheckOwnedDir(desk.folder)
	if folder != nil && !errors.Is(folder, errors.ErrUnsupported) {
		t.Error(folder)
	}

	if inFile {
		must(t, files.CheckPrivateFile(desk.path("af.key")))
	}
}

// checkSignOut signs out twice, checks that nothing is left, and signs in once more.
func checkSignOut(t *testing.T, desk computer, old spiffe.Key) {
	t.Helper()

	_, _, first := desk.state.SignOut(t.Context(), nil)
	_, _, second := desk.state.SignOut(t.Context(), nil)
	must(t, errors.Join(first, second))

	_, _, err := desk.state.Load(t.Context())
	if !errors.Is(err, identity.ErrNotSignedIn) || desk.has("signin.json") ||
		desk.has("af.key") || desk.has("signin.store") || len(desk.store.items) != 0 {
		t.Errorf("after the sign-out: %v", err)
	}

	_, errNew := desk.signs(t, false, 1)
	_, key, errKey := desk.state.Load(t.Context())
	must(t, errors.Join(errNew, errKey))

	if reflect.DeepEqual(old.Reveal(), key.Reveal()) {
		t.Error("the key from before the sign-out is back")
	}
}

// signin.json says where the key is, else a key's file, else the wish, else the
// system. The store's record refuses the wish, and a silent store is no reason for
// a file.
func TestSignInChoosesThePlace(t *testing.T) {
	t.Parallel()

	// A saved sign-in, or only its key: an item or a file without signin.json.
	saved := func(inFile, whole bool) func(*testing.T, computer) {
		return func(t *testing.T, desk computer) {
			t.Helper()
			desk.save(t, inFile)

			if !whole {
				must(t, os.Remove(desk.path("signin.json")))
			}
		}
	}
	// A first sign-in that gets interrupted, and then a locked store.
	interrupted := func(t *testing.T, desk computer) {
		t.Helper()

		_ = desk.state.SignIn(t.Context(), false, unanswered)
		desk.store.fails["get"] = secret.ErrLocked
	}
	// A first sign-in at a locked store, which never gets as far as a choice.
	tried := func(t *testing.T, desk computer) {
		t.Helper()

		desk.store.fails["get"] = secret.ErrLocked
		interrupted(t, desk)
	}
	none := func(*testing.T, computer) {}
	answers := func(failure error) func(*testing.T, computer) {
		return func(_ *testing.T, desk computer) { desk.store.fails["get"] = failure }
	}
	refused := identity.ErrKeyInSystemStore

	for name, test := range map[string]struct {
		before  func(*testing.T, computer)
		want    bool // The wish for a file.
		refused error
		inFile  bool // Whether the key's file is there afterwards.
	}{
		"the record says the store":  {saved(false, true), true, refused, false},
		"a file that's there":        {saved(true, false), false, nil, true},
		"a wish":                     {none, true, nil, true},
		"a wish, and an item":        {saved(false, false), true, refused, false},
		"a wish after interruption":  {interrupted, true, refused, false},
		"a wish after a locked try":  {tried, true, nil, true},
		"a wish, and a locked store": {answers(secret.ErrLocked), true, nil, true},
		"a wish, and no store":       {answers(secret.ErrNoStore), true, nil, true},
		"a wish, and a silent store": {
			answers(secret.ErrUnavailable), true, secret.ErrUnavailable, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			desk := newComputer(t)
			desk.state.System(false)
			test.before(t, desk)

			_, err := desk.signs(t, test.want, 1)
			if !errors.Is(err, test.refused) || desk.has("af.key") != test.inFile {
				t.Errorf("%v, a key file: %t", err, desk.has("af.key"))
			}
		})
	}
}

// A lower sequence number never takes the place of a higher one of the same server.
func TestSignInKeepsTheNewerBundle(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	_, errHigh := desk.signs(t, true, 2)
	_, errLow := desk.signs(t, true, 1)
	signIn, _, err := desk.state.Load(t.Context())
	must(t, errors.Join(errHigh, errLow, err))

	if !strings.Contains(string(signIn.TrustBundle), `"spiffe_sequence":2`) {
		t.Error(string(signIn.TrustBundle))
	}
}

// An answer that fails, or doesn't fit the key, replaces nothing. The key stays for
// the next try, and a broken file takes a new sign-in.
func TestSignInRefusesAnAnswer(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	other := newComputer(t)
	other.state.System(true)

	err := other.state.SignIn(t.Context(), false, unanswered)
	if !errors.Is(err, errAnswer) || other.has("signin.json") || !other.has("af.key") {
		t.Errorf("a failed answer: %v", err)
	}

	desk.write(t, "signin.json", []byte("made-up broken file"))
	_, err = desk.signs(t, true, 1)
	must(t, err)

	before, err := os.ReadFile(desk.path("signin.json"))
	must(t, err)

	key, _ := spiffetest.NewKey(t)
	another := desk.signIn(t, key, 1)

	err = desk.state.SignIn(t.Context(), false,
		func(context.Context, spiffe.Key, bool) (identity.LocalSignIn, error) {
			return another, nil
		})

	after, errRead := os.ReadFile(desk.path("signin.json"))
	must(t, errRead)

	if err == nil || !bytes.Equal(before, after) {
		t.Errorf("a certificate for another key: %v", err)
	}
}

func TestSignOutBrokenRecord(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	desk.save(t, true)
	desk.write(t, "signin.json", []byte("made-up broken file"))

	_, remote, cleanup := desk.state.SignOut(t.Context(), nil)
	must(t, cleanup)

	if !errors.Is(remote, identity.ErrBrokenSignIn) ||
		desk.has("signin.json") || desk.has("af.key") {
		t.Errorf("sign-out with a broken record: %v", remote)
	}
}

// A sign-out that can't delete the key still deletes af's own files, and names the
// item. So a locked store has a way to a key in a file.
func TestSignOutKeyStays(t *testing.T) {
	t.Parallel()

	desk := newComputer(t)
	desk.state.System(false)
	_, errIn := desk.signs(t, false, 1)
	desk.store.fails["get"], desk.store.fails["delete"] = secret.ErrLocked, secret.ErrLocked

	_, _, err := desk.state.SignOut(t.Context(), nil)
	if errIn != nil || err == nil || !errors.Is(err, identity.ErrKeychainLocked) ||
		!strings.Contains(err.Error(), item) || desk.has("signin.json") {
		t.Fatal(errIn, err)
	}

	_, err = desk.signs(t, true, 1)
	must(t, err)
}
