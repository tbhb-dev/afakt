// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The host's certificate from the server, in the harness of a whole start: the
// worker, its supervisor's program, the server's workload API, and the proxy.

package supervisor

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// noteBootFiles notes for a test what the guest boots from, and the host's key.
func noteBootFiles(folder *os.Root, boot vmprovider.Boot) error {
	files, err := os.ReadFile(filepath.Join("boot", "initrd.boot"))

	return errors.Join(err, folder.WriteFile("guest-files", files, 0o600),
		folder.WriteFile(restartKey, boot.Identity.Key.Reveal(), 0o600))
}

// noteKeptKey notes for a test that the supervisor still has the host's key.
func noteKeptKey(folder *os.Root, boot vmprovider.Boot) error {
	key := boot.Identity.Key.Reveal()
	if slices.Equal(key, make([]byte, len(key))) {
		return nil
	}

	return folder.WriteFile(restartKept, nil, 0o600)
}

// Never: a wrong answer that gets used. The workload fails to start, and no machine
// boots.
func TestNoMachineBootsWithAWrongCertificate(t *testing.T) {
	t.Parallel()

	const other = "spiffe://" + workloadapitest.Domain + "/workload/workload_01other"

	for name, wrong := range map[string]wrongAnswer{
		"another authority": func(
			_ *spiffetest.Authority, names []string, key crypto.PublicKey,
		) (*spiffetest.Authority, []string, crypto.PublicKey) {
			return spiffetest.NewAuthority(t, workloadapitest.Domain), names, key
		},
		"another key": func(
			authority *spiffetest.Authority, names []string, _ crypto.PublicKey,
		) (*spiffetest.Authority, []string, crypto.PublicKey) {
			_, key := spiffetest.NewKey(t)

			return authority, names, key
		},
		"another ID": answering([]string{other}),
		"two IDs": answering([]string{
			other, "spiffe://" + workloadapitest.Domain + "/workload/workload_01second",
		}),
		"no ID": answering(nil),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			expectNoMachine(t, wrong)
		})
	}
}

// answering is a wrong answer with these IDs.
func answering(names []string) wrongAnswer {
	return func(
		authority *spiffetest.Authority, _ []string, key crypto.PublicKey,
	) (*spiffetest.Authority, []string, crypto.PublicKey) {
		return authority, names, key
	}
}

func expectNoMachine(t *testing.T, wrong wrongAnswer) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), restartLimit)
	t.Cleanup(cancel)

	world := newRestart(ctx, t, false)
	world.wrong = wrong

	err := world.worker.RunInstance(ctx, world.claimAndRestart(ctx, 2), 2, always, world.reissue(2))

	_, started := os.Stat(filepath.Join(world.dir, restartStarted))
	if err == nil || !errors.Is(started, fs.ErrNotExist) ||
		!strings.Contains(world.log(), "no certificate of this workload") {
		t.Fatalf("%v, a machine: %v\n%s", err, started, world.log())
	}
}

// Never: a key that somebody can find. After a start and its stop, and after a failed
// start, the host's key is in no file of the worker: not in the workload's folder,
// its boot record, a log, or the guest's files. The supervisor's own copy is cleared,
// and nothing prints it.
//
// Requirement 01mb5d60zqeemabqr7zsee5xn0, identity-not-in-records.
func TestNoHostKeyIsFound(t *testing.T) {
	t.Parallel()

	for name, fails := range map[string]bool{"a start and its stop": false, "a failed start": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			expectNoKey(t, fails)
		})
	}
}

func expectNoKey(t *testing.T, fails bool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), restartLimit)
	t.Cleanup(cancel)

	world := newRestart(ctx, t, false)

	if fails { // The supervisor has its certificate by then, and no proxy starts.
		err := os.WriteFile(filepath.Join(world.dir, restartProxy), []byte("/nowhere"), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := world.worker.RunInstance(ctx, world.claimAndRestart(ctx, 2), 2, always, world.reissue(2))
	if (err != nil) != fails {
		t.Fatal(err, world.log())
	}

	if !fails {
		world.expectExit(ctx, false)
	}

	world.searchForKey()
}

// keyForms are the ways in which a private key, in the DER of PKCS #8, could be
// somewhere: as it is, its secret number alone, as text, or in PEM.
func keyForms(t *testing.T, der []byte) [][]byte {
	t.Helper()

	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}

	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		t.Fatal("not the key that the test knows")

		return nil
	}

	scalar, err := key.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	return [][]byte{
		der, scalar, fmt.Appendf(nil, "%x", scalar),
		[]byte(base64.StdEncoding.EncodeToString(der)[:64]), []byte("PRIVATE KEY"),
	}
}

// searchForKey fails if a file of the worker has the key that the stand-in noted, or
// if the supervisor kept its copy.
func (world *restart) searchForKey() {
	world.t.Helper()

	noted := filepath.Join(world.dir, restartKey)

	der, errRead := os.ReadFile(filepath.Clean(noted))

	err := errors.Join(errRead, os.Remove(noted))
	if err != nil {
		world.t.Fatal(err, world.log())
	}

	key := handover.NewKey(der)
	identity := vmprovider.Identity{Certificate: nil, Key: key}
	printed := fmt.Sprintf("%v %+v %#v %s %x", identity, identity, key, key, key)
	searched := 0

	forms := keyForms(world.t, der)
	world.readSmall(world.dir, func(data []byte) {
		searched++

		for _, form := range forms {
			if bytes.Contains(data, form) || strings.Contains(printed, string(form)) {
				world.t.Error("the host's key is where somebody can find it")
			}
		}
	})

	_, kept := os.Stat(filepath.Join(world.dir, restartKept))
	if searched < 4 || !errors.Is(kept, fs.ErrNotExist) {
		world.t.Fatalf("%d files searched, and the supervisor's copy: %v", searched, kept)
	}
}
