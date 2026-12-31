// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bootfiles

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// entry is one file of a cpio archive.
type entry struct {
	name        string
	mode        uint64
	owner, data string // the owner is the user and the group, in hex
}

func must[T any](value T, err error) T { //nolint:ireturn // The caller's own type.
	if err != nil {
		panic(err)
	}

	return value
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

const (
	workload = "workload_01made0up"
	domain   = "prod.example.com"
)

// files makes a server's authority, and the boot files of the workload's guest from its bundle.
func files(t *testing.T) (*spiffetest.Authority, Guest) {
	t.Helper()

	authority := spiffetest.NewAuthority(t, domain)
	bundle := must(authority.Bundle(t).Marshal())

	guest, err := New(domain, bundle, workload)
	check(t, err)

	return authority, guest
}

// unpack reads a "newc" archive, which has to end with its trailer. It returns
// the files and the set of their inode numbers.
func unpack(t *testing.T, archive []byte) ([]entry, map[string]bool) {
	t.Helper()

	entries, inodes := []entry{}, map[string]bool{}

	offset := 0
	// take returns the next size bytes, and skips to a multiple of 4.
	take := func(size int) string {
		taken := string(archive[offset : offset+size])
		offset = (offset + size + 3) &^ 3

		return taken
	}
	number := func(header string, field int) uint64 {
		return must(strconv.ParseUint(header[6+8*field:14+8*field], 16, 32))
	}

	for {
		header := string(archive[offset : offset+110])
		if header[:6] != "070701" {
			t.Fatalf("magic %q at %d", header[:6], offset)
		}

		length := int(number(header, 11)) //nolint:gosec // 32 bits.
		name := strings.TrimSuffix(take(110 + length)[110:], "\x00")
		data := take(int(number(header, 6))) //nolint:gosec // 32 bits.

		if name == "TRAILER!!!" {
			if offset != len(archive) {
				t.Fatalf("%d bytes after the trailer", len(archive)-offset)
			}

			return entries, inodes
		}

		inodes[header[6:14]] = true
		entries = append(entries, entry{name, number(header, 1), header[22:38], data})
	}
}

// file writes a new file in folder and returns its path.
func file(t *testing.T, folder, name string, data []byte) string {
	t.Helper()

	path := filepath.Join(folder, name)
	check(t, os.WriteFile(path, data, 0o600))

	return path
}

func gone(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		_, err := os.Lstat(path)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there: %v", path, err)
		}
	}
}

// signIn is the handshake of the two ends, the guest's as it reads its boot files in folder.
func signIn(t *testing.T, host *tls.Certificate, folder string) error {
	t.Helper()

	trusted, err := guestcheck.Read(folder)
	if err != nil {
		return err
	}

	serverConn, clientConn := net.Pipe()

	t.Cleanup(func() { _, _ = serverConn.Close(), clientConn.Close() })

	var config tls.Config

	config.MinVersion, config.NextProtos = tls.VersionTLS13, []string{"h2"}
	config.Certificates = []tls.Certificate{*host}

	done := make(chan error, 1)

	go func() { done <- tls.Server(serverConn, &config).HandshakeContext(t.Context()) }()

	errClient := tls.Client(clientConn, trusted.ClientConfig()).HandshakeContext(t.Context())

	return errors.Join(errClient, <-done)
}

func TestBootFiles(t *testing.T) {
	t.Parallel()

	authority, guest := files(t)
	folder := t.TempDir()
	source := file(t, folder, "initrd", []byte("image")) // 5 bytes
	target := filepath.Join(folder, "initrd.signed")

	check(t, guest.WriteInitrd(source, target))

	// Only its user can read it, as with the source. Windows has no such bits, and gives both the same ones.
	if mode := must(os.Stat(target)).Mode(); mode.Perm() != must(os.Stat(source)).Mode().Perm() {
		t.Errorf("mode %v", mode)
	}

	written := must(os.ReadFile(filepath.Clean(target)))
	if !bytes.HasPrefix(written, []byte("image\x00\x00\x00070701")) {
		t.Fatalf("start %q", written[:16])
	}

	entries, inodes := unpack(t, written[8:])
	root := strings.Repeat("0", 16)
	want := []entry{
		{"guestconn", 0o040700, root, ""},
		{"guestconn/authorities.pem", 0o100600, root, string(guest.Authorities)},
		{
			"guestconn/workload-id",
			0o100600,
			root,
			"spiffe://" + domain + "/workload/" + workload + "\n",
		},
	}

	if !slices.Equal(entries, want) || len(inodes) != len(want) {
		t.Fatalf("names, modes, owners, inodes or contents differ: %d entries", len(entries))
	}

	// What the guest's kernel unpacks signs in with the host.
	boot := filepath.Join(folder, BootFolder)
	check(t, os.Mkdir(boot, 0o700))

	for _, found := range entries[1:] {
		file(t, folder, found.name, []byte(found.data))
	}

	check(t, signIn(t, authority.Workload(t, workload), boot))

	// Each file takes one page of the guest's folder in memory.
	if len(guest.Authorities) > 4<<10 || len(guest.WorkloadID) > 4<<10 {
		t.Errorf("%d and %d bytes", len(guest.Authorities), len(guest.WorkloadID))
	}
}

// Requirement 01mb5g7rrjfxnay8mda9m4xajn, not-in-boot-files.
// Safety: nothing that the guest boots from has a private key of this connection.
func TestNoPrivateKey(t *testing.T) {
	t.Parallel()

	authority, guest := files(t)
	folder := t.TempDir()
	target := filepath.Join(folder, "initrd.boot")

	check(t, guest.WriteInitrd(file(t, folder, "initrd", nil), target))

	written := must(os.ReadFile(filepath.Clean(target)))

	key, ok := authority.Workload(t, workload).PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		t.Fatal("not the key that the test knows")
	}

	encoded := must(x509.MarshalPKCS8PrivateKey(key))

	for name, secret := range map[string][]byte{
		"a key in PEM":             []byte("PRIVATE KEY"),
		"the host's key":           must(key.Bytes()),
		"the host's key in PKCS 8": encoded,
		"the host's key in base64": []byte(base64.StdEncoding.EncodeToString(encoded)[:64]),
	} {
		if bytes.Contains(written, secret) {
			t.Errorf("the boot files have %s", name)
		}
	}
}

// The authorities are exactly the ones of the trust bundle.
func TestAuthoritiesOfTheBundle(t *testing.T) {
	t.Parallel()

	authority, guest := files(t)

	block, rest := pem.Decode(guest.Authorities)
	if block == nil || len(rest) != 0 || !bytes.Equal(block.Bytes, authority.Certificate.Raw) {
		t.Errorf("authorities: %s", guest.Authorities)
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	bundle := must(spiffetest.NewAuthority(t, domain).Bundle(t).Marshal())

	for _, id := range []string{"", "a/b", "a b", ".."} {
		_, err := New(domain, bundle, id)
		if !errors.Is(err, spiffe.ErrID) {
			t.Errorf("boot files for the workload %q: %v", id, err)
		}
	}

	_, errDomain := New("spiffe://"+domain, bundle, workload)
	_, errBundle := New(domain, []byte("{}"), workload)

	if !errors.Is(errDomain, spiffe.ErrID) || !errors.Is(errBundle, spiffe.ErrBundle) {
		t.Errorf("a bad trust domain or bundle: %v, %v", errDomain, errBundle)
	}
}

func TestWriteInitrdFails(t *testing.T) {
	t.Parallel()

	_, guest := files(t)
	folder := t.TempDir()
	source := file(t, folder, "initrd", []byte("image"))
	taken := file(t, folder, "taken", []byte("kept"))
	target := filepath.Join(folder, "initrd.signed")

	err := guest.WriteInitrd(source, taken)
	if !errors.Is(err, fs.ErrExist) || string(must(os.ReadFile(filepath.Clean(taken)))) != "kept" {
		t.Errorf("a target that exists: %v", err)
	}

	err = guest.WriteInitrd(filepath.Join(folder, "absent"), target)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no source: %v", err)
	}

	// A folder opens, but doesn't read.
	if guest.WriteInitrd(folder, target) == nil {
		t.Error("the copy of a folder worked")
	}

	gone(t, target)
}

func TestDiscardInitrd(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := file(t, folder, "initrd", []byte("key"))
	link := filepath.Join(folder, "link")
	check(t, os.Link(path, link))

	check(t, DiscardInitrd(path))
	gone(t, path)

	if size := must(os.Stat(link)).Size(); size != 0 {
		t.Errorf("the other name has %d bytes", size)
	}

	check(t, DiscardInitrd(path)) // missing
}

// failed reports whether err has the failure of the operation op.
func failed(err error, op string) bool {
	return err != nil && strings.Contains(err.Error(), op+" ")
}

func TestDiscardInitrdFails(t *testing.T) {
	t.Parallel()

	if os.Geteuid() < 0 {
		t.Skip(
			"Windows fails in other ways, and removes files from a folder without write permission",
		)
	}

	// An empty folder can't be truncated, but it can be removed.
	empty := filepath.Join(t.TempDir(), "empty")
	check(t, os.Mkdir(empty, 0o700))

	err := DiscardInitrd(empty)
	if !failed(err, "truncate") || failed(err, "remove") {
		t.Errorf("truncation: %v", err)
	}

	gone(t, empty)

	if os.Geteuid() == 0 {
		t.Skip("root removes files from any folder")
	}

	// A file in a folder without write permission can only be truncated.
	locked := t.TempDir()
	path := file(t, locked, "initrd", []byte("key"))
	check(t, os.Chmod(locked, 0o500))                       //nolint:gosec // A folder.
	t.Cleanup(func() { check(t, os.Chmod(locked, 0o700)) }) //nolint:gosec // A folder.

	err = DiscardInitrd(path)
	if !errors.Is(err, fs.ErrPermission) || !failed(err, "remove") || failed(err, "truncate") {
		t.Errorf("removal: %v", err)
	}

	if size := must(os.Stat(path)).Size(); size != 0 {
		t.Errorf("%d bytes left", size)
	}
}
