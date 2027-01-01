// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	item    = "afakt-af/key"
	domain  = "prod.example.com"
	address = "https://af-api.example.com:8444"
	client  = "made-up-client"
)

// memory is a system's store, which notes each call and can fail one kind of call.
type memory struct {
	mu    sync.Mutex
	items map[string][]byte
	calls []string
	fails map[string]error
}

func newMemory() *memory {
	return &memory{
		mu: sync.Mutex{}, items: map[string][]byte{}, calls: nil, fails: map[string]error{},
	}
}

func (m *memory) ForbidPrompts() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.call("forbid")
}

func (m *memory) Put(_ context.Context, name string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := m.call("put")
	if _, there := m.items[name]; there && err == nil {
		err = secret.ErrExists
	}

	if err == nil {
		m.items[name] = bytes.Clone(value)
	}

	return err
}

func (m *memory) Get(_ context.Context, name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := m.call("get")
	value, there := m.items[name]

	if !there && err == nil {
		err = secret.ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	return bytes.Clone(value), nil
}

func (m *memory) Delete(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := m.call("delete")
	if _, there := m.items[name]; !there && err == nil {
		err = secret.ErrNotFound
	}

	if err == nil {
		delete(m.items, name)
	}

	return err
}

// called returns the calls so far.
func (m *memory) called() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.calls)
}

func (m *memory) call(name string) error {
	m.calls = append(m.calls, name)

	return m.fails[name]
}

// places are the two choices of where a key is.
func places() map[string]bool { return map[string]bool{"in a file": true, "in the store": false} }

// computer is one computer with a server's authority.
type computer struct {
	folder    string
	store     *memory
	state     *afstate.State
	authority *spiffetest.Authority
}

func newComputer(t *testing.T) computer {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "state", "af")

	store := newMemory()

	return computer{
		folder: folder, store: store, state: afstate.New(folder, store),
		authority: spiffetest.NewAuthority(t, domain),
	}
}

func (c computer) path(name string) string { return filepath.Join(c.folder, name) }

// signIn is what the server's answer for this key makes, with a bundle of this
// sequence number.
func (c computer) signIn(t *testing.T, key spiffe.Key, sequence uint64) identity.LocalSignIn {
	t.Helper()

	signer, signs := key.Reveal().(crypto.Signer)
	if !signs {
		t.Fatal("not a key that signs")
	}

	party, errID := spiffe.AFID(c.authority.Domain, client)
	bundle, errBundle := spiffe.NewBundle(c.authority.Domain, sequence, c.authority.Certificate)

	must(t, errID)
	must(t, errBundle)

	trust, err := bundle.Marshal()
	must(t, err)

	block := new(pem.Block)
	block.Type = "CERTIFICATE"

	block.Bytes = c.authority.IssueFor(t, signer.Public(), []string{party.String()}).Raw

	return identity.LocalSignIn{
		Address: address, TrustDomain: domain, TrustBundle: trust, ClientID: client,
		Certificate: string(pem.EncodeToMemory(block)), KeyInFile: false,
	}
}

// answer is the server's part of a sign-in, with a bundle of this sequence number.
func (c computer) answer(t *testing.T, sequence uint64) afstate.Exchange {
	t.Helper()

	return func(_ context.Context, key spiffe.Key, _ bool) (identity.LocalSignIn, error) {
		return c.signIn(t, key, sequence), nil
	}
}

// save writes the sign-in and its key as a finished sign-in leaves them.
func (c computer) save(t *testing.T, inFile bool) (identity.LocalSignIn, []byte) {
	t.Helper()

	key, _ := spiffetest.NewKey(t)
	stored := der(t, key)

	signIn := c.signIn(t, key, 1)
	signIn.KeyInFile = inFile

	if inFile {
		c.write(t, "af.key", stored)
	} else {
		c.store.items[item] = stored
	}

	data, err := json.Marshal(signIn)
	must(t, err)
	c.write(t, "signin.json", data)

	return signIn, stored
}

func (c computer) write(t *testing.T, name string, data []byte) {
	t.Helper()

	must(t, os.MkdirAll(filepath.Dir(c.folder), 0o700))
	must(t, folders.PrepareDirectory(c.folder))
	must(t, atomicfile.Replace(c.path(name), data))
}

// der is a key as it's stored.
func der(t *testing.T, key spiffe.Key) []byte {
	t.Helper()

	encoded, err := x509.MarshalPKCS8PrivateKey(key.Reveal())
	must(t, err)

	return encoded
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
