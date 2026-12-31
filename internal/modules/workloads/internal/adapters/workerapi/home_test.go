// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A worker's computer: its folder and its store of secrets, with places to make
// a step fail or to stop the program there.

package workerapi_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// store is the system's store of secrets, where a worker has one.
type store struct{ fake *secretstest.Fake }

func (s store) Write(ctx context.Context, name string, value []byte) error {
	_, err := s.fake.Put(ctx, name, value)

	return err
}

func (s store) Read(
	ctx context.Context,
	name string,
) ([]byte, error) {
	return s.fake.Get(ctx, name)
}

func (s store) Delete(ctx context.Context, name string) error { return s.fake.Delete(ctx, name) }

const (
	firstWorker           = "worker1"
	stepReadKey, stepSign = "read the key", "sign"
)

// stopped is what a test panics with to stop the worker's program.
type stopped struct{ at string }

// texts are the forms that a private key can take in a text.
func texts(t *testing.T, key *ecdsa.PrivateKey) []string {
	t.Helper()

	scalar, err := key.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return []string{
		string(scalar), hex.EncodeToString(scalar), base64.RawStdEncoding.EncodeToString(scalar),
		base64.RawURLEncoding.EncodeToString(scalar), new(big.Int).SetBytes(scalar).String(),
		strings.Trim(fmt.Sprintf("%d", scalar), "[]"), base64.RawStdEncoding.EncodeToString(der),
	}
}

// home is what stays of a worker when its program ends.
type home struct {
	t     *testing.T
	path  string
	store store
	// before runs before each step, and its error is that step's.
	before func(step string) error
	// write is the folder's hook for each step of writing a file.
	write func(step atomicfile.Step, path string) error

	mu   sync.Mutex
	made []string // Each private key and certificate request, as texts.
}

func newHome(t *testing.T) *home {
	t.Helper()

	path, err := scratch()
	if err != nil {
		t.Fatal(err)
	}

	// A program that a test stops in a write leaves its file open, which keeps
	// Windows from deleting it.
	t.Cleanup(func() { _ = os.RemoveAll(path) })

	return &home{
		t: t, path: path, store: store{secretstest.NewFake(0)}, mu: sync.Mutex{}, made: nil,
		before: func(string) error { return nil }, write: nil,
	}
}

// scratch makes a folder whose removal can fail without failing the test.
func scratch() (string, error) { return os.MkdirTemp("", "worker") }

func (h *home) folder() workerrecord.Folder {
	return workerrecord.Folder{Path: h.path, Writer: atomicfile.Writer{Fail: h.write}}
}

// member is one start of the worker's program.
func (h *home) member(s *stand) app.Membership {
	made := workerapi.Membership(h.folder(), workerkey.New(h.folder(), h.store))
	made.Now, made.Random = s.now, func() float64 { return 0.99 }

	records, key, request, connect := made.Records, made.Key, made.NewRequest, made.Connect
	made.Records = steps{Records: records, h: h}
	made.Key = keys{LastingKey: key, h: h}
	made.NewRequest = func() (spiffe.Key, spiffe.Secret, error) {
		private, csr, err := request()
		h.remember(private, csr)

		if err == nil {
			err = h.before("new request")
		}

		return private, csr, err
	}
	made.Connect = func(address string, config *tls.Config) (app.Link, error) {
		err := h.before("connect")
		if err != nil {
			return nil, err
		}

		link, err := connect(address, config)

		return wire{Link: link, h: h}, err
	}

	return made
}

func (h *home) remember(private spiffe.Key, csr spiffe.Secret) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if key, ok := private.Reveal().(*ecdsa.PrivateKey); ok {
		h.made = append(h.made, texts(h.t, key)...)
	}

	h.made = append(h.made, strings.Split(strings.TrimSpace(csr.Reveal()), "\n")[1])
}

type steps struct {
	app.Records

	h *home
}

func (r steps) Read() (app.ServerRecord, error) {
	err := r.h.before("read the file")
	if err != nil {
		return app.ServerRecord{}, err
	}

	return r.Records.Read()
}

func (r steps) Write(server app.ServerRecord) error {
	err := r.h.before("write the file")
	if err != nil {
		return err
	}

	err = r.Records.Write(server)
	if err != nil {
		return err
	}

	return r.h.before("after the file is written")
}

func (r steps) SetTrustBundle(bundle jsontext.Value) error {
	return r.Records.SetTrustBundle(bundle)
}

type keys struct {
	app.LastingKey

	h *home
}

func (k keys) Key(ctx context.Context) (crypto.Signer, error) {
	err := k.h.before(stepReadKey)
	if err != nil {
		return nil, err
	}

	return k.LastingKey.Key(ctx)
}

func (k keys) Statement(
	ctx context.Context, subject spiffe.ID, request spiffe.Secret, now time.Time,
) (spiffe.Secret, error) {
	err := k.h.before(stepSign)
	if err != nil {
		return spiffe.Secret{}, err
	}

	return k.LastingKey.Statement(ctx, subject, request, now)
}

type wire struct {
	app.Link

	h *home
}

func (w wire) Join(ctx context.Context, message app.JoinMessage) (app.Issued, error) {
	err := w.h.before("send the join")
	if err != nil {
		return app.Issued{}, err
	}

	issued, err := w.Link.Join(ctx, message)

	failed := w.h.before("after the answer")
	if failed != nil {
		return app.Issued{}, failed
	}

	return issued, err
}

func (w wire) Whoami(ctx context.Context) (string, error) {
	err := w.h.before("ask who")
	if err != nil {
		return "", err
	}

	return w.Link.Whoami(ctx)
}

// who is a worker's account of itself.
func who(name string) app.Applicant {
	return app.Applicant{
		Name: name, Version: "dev", OS: "linux", Architecture: "amd64", Hypervisor: "",
	}
}

func silent() *slog.Logger { return slog.New(slog.DiscardHandler) }
