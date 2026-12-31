// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errNoRead = errors.New("the process reads nothing")

// testInput is what the main process has read of its input, and how often that
// input has ended.
type testInput struct {
	mu   sync.Mutex
	got  bytes.Buffer
	ends int
	// refuse, if set, has each write take only half of what it gets and fail,
	// after it has been called.
	refuse func()
	// ended closes at the first end of the input, if it's set.
	ended chan struct{}
}

func (i *testInput) write(data []byte) (int, error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.refuse != nil {
		i.refuse()

		count, err := i.got.Write(data[:len(data)/2])

		return count, errors.Join(errNoRead, err)
	}

	count, err := i.got.Write(data)

	return count, errors.Join(err)
}

func (i *testInput) end() {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.ends++
	if i.ends == 1 && i.ended != nil {
		close(i.ended)
	}
}

func (i *testInput) read() (string, int) {
	i.mu.Lock()
	defer i.mu.Unlock()

	return i.got.String(), i.ends
}

// superviseInput starts a supervisor whose main process gets data as its input.
func superviseInput(t *testing.T, data []byte, refuse func(*world)) (*world, *session) {
	t.Helper()

	ctx, fixture := newWorld(t, realProxy)
	fixture.guest.input.ended = make(chan struct{})

	if refuse != nil {
		fixture.guest.input.refuse = func() { refuse(fixture) }
	}

	instance := fixture.instance(ctx, http.StatusOK)
	instance.Input = data
	instance.Receipt.StdinContent = &workloads.ContentRef{
		ID: "content", Size: int64(len(data)), Digest: domain.Digest(data),
	}

	got, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || got == nil {
		t.Fatal(err)

		return fixture, new(session)
	}

	t.Cleanup(got.Close)

	state, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")
	}

	if create := receive(ctx, t, fixture.guest.created); create == nil || !create.Stdin {
		t.Fatalf("the container has no input: %+v", create)
	}

	return fixture, state
}

// The main process gets all of its input, and then its end, once.
func TestSuperviseGivesTheWholeInput(t *testing.T) {
	t.Parallel()

	for name, data := range map[string][]byte{
		"empty": {},
		// The most that the server stores, which the order to the workload proxy has to take.
		"largest": bytes.Repeat([]byte("a"), domain.MaxInputSize),
		"large":   bytes.Repeat([]byte("abc\x00"), 1<<18),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fixture, state := superviseInput(t, data, nil)

			<-fixture.guest.input.ended
			close(fixture.guest.exited)
			<-state.outputDone

			got, ends := fixture.guest.input.read()
			if got != string(data) || ends != 1 {
				t.Errorf("got %d of %d bytes, and %d ends", len(got), len(data), ends)
			}
		})
	}
}

// Safety: a process that can't get all of its input never sees the end of it,
// and the boot ends with an error.
func TestSuperviseNeverEndsACutInput(t *testing.T) {
	t.Parallel()

	fixture, state := superviseInput(t, []byte("a prompt"), func(*world) {})

	<-state.Ended()

	got, ends := fixture.guest.input.read()
	if got != "a pr" || state.Err() == nil || ends != 0 {
		t.Errorf("got %q, the error %v, and %d ends", got, state.Err(), ends)
	}
}

// A command may end without reading its input, which is no failure.
func TestSuperviseLetsACommandIgnoreItsInput(t *testing.T) {
	t.Parallel()

	var once sync.Once

	_, state := superviseInput(t, []byte("a prompt"), func(fixture *world) {
		once.Do(func() { close(fixture.guest.exited) })
	})

	<-state.outputDone

	select {
	case <-state.Ended():
		t.Errorf("the boot ended: %v", state.Err())
	case <-time.After(inputGrace + time.Second):
	}
}

func certificate(t *testing.T, name string, usage x509.ExtKeyUsage) tls.Certificate {
	t.Helper()

	identity, err := newCertificate(name, usage)
	if err != nil {
		t.Fatal(err)
	}

	return identity
}

// newCertificate is [certificate] for a fixture that runs as its own program.
func newCertificate(name string, usage x509.ExtKeyUsage) (tls.Certificate, error) {
	var identity tls.Certificate

	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return identity, fmt.Errorf("make a key: %w", err)
	}

	cert := new(x509.Certificate)
	cert.SerialNumber = big.NewInt(1)
	cert.NotBefore, cert.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	cert.IsCA, cert.BasicConstraintsValid = true, true
	cert.KeyUsage, cert.ExtKeyUsage = x509.KeyUsageDigitalSignature|x509.KeyUsageCertSign, []x509.ExtKeyUsage{
		usage,
	}
	cert.DNSNames = []string{name}

	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, key)
	if err != nil {
		return identity, fmt.Errorf("sign a certificate: %w", err)
	}

	identity.Certificate, identity.PrivateKey = [][]byte{der}, key

	return identity, nil
}
