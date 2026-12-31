// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bootfiles

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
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

func credentials(t *testing.T) (guestclient.Identity, Guest) {
	t.Helper()

	host, guest, err := New()
	if err != nil {
		panic(err)
	}

	return host, guest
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

func signIn(t *testing.T, host guestclient.Identity, guest Guest) error {
	t.Helper()

	serverConn, clientConn := net.Pipe()

	t.Cleanup(func() { _, _ = serverConn.Close(), clientConn.Close() })

	guestCert := must(x509.ParseCertificate(host.Guest))

	clients := x509.NewCertPool()
	clients.AddCert(guestCert)

	var serverCfg tls.Config

	serverCfg.MinVersion = tls.VersionTLS13
	serverCfg.Certificates = []tls.Certificate{host.Certificate}
	serverCfg.ClientAuth = tls.RequireAndVerifyClientCert
	serverCfg.ClientCAs = clients
	serverCfg.NextProtos = []string{"h2"}

	serverTLS := tls.Server(serverConn, &serverCfg)

	hostCert := must(x509.ParseCertificate(guest.HostCertificate))

	roots := x509.NewCertPool()
	roots.AddCert(hostCert)

	pair := must(tls.X509KeyPair(guest.ClientCertificate, guest.ClientKey))

	var clientCfg tls.Config

	clientCfg.MinVersion = tls.VersionTLS13
	clientCfg.ServerName = serverName
	clientCfg.RootCAs = roots
	clientCfg.Certificates = []tls.Certificate{pair}
	clientCfg.NextProtos = []string{"h2"}

	clientTLS := tls.Client(clientConn, &clientCfg)

	done := make(chan error, 1)

	go func() { done <- serverTLS.HandshakeContext(t.Context()) }()

	errClient := clientTLS.HandshakeContext(t.Context())
	errServer := <-done

	return errors.Join(errClient, errServer)
}

func TestBootFiles(t *testing.T) {
	t.Parallel()

	host, guest := credentials(t)
	folder := t.TempDir()
	source := file(t, folder, "initrd", []byte("image")) // 5 bytes
	target := filepath.Join(folder, "initrd.signed")

	check(t, guest.WriteInitrd(source, target))

	if mode := must(os.Stat(target)).Mode(); mode.Perm() != 0o600 {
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
		{"guestconn/host.der", 0o100600, root, string(guest.HostCertificate)},
		{"guestconn/client.pem", 0o100600, root, string(guest.ClientCertificate)},
		{"guestconn/client.key", 0o100600, root, string(guest.ClientKey)},
	}

	if !slices.Equal(entries, want) || len(inodes) != len(want) {
		t.Fatalf("names, modes, owners, inodes or contents differ: %d entries", len(entries))
	}

	// What the guest's kernel unpacks signs in with the host, and is gone then.
	boot := filepath.Join(folder, BootFolder)
	check(t, os.Mkdir(boot, 0o700))

	paths := make([]string, 0, len(entries))
	for _, found := range entries[1:] {
		paths = append(paths, file(t, folder, found.name, []byte(found.data)))
	}

	read, err := ReadGuest(boot)
	check(t, err)
	gone(t, paths...)

	check(t, signIn(t, host, read))
}

func TestPrivateKeyMask(t *testing.T) {
	t.Parallel()

	key := PrivateKey("secret-material")

	text, err := key.MarshalText()
	check(t, err)

	for _, got := range []string{
		fmt.Sprintf("%s", key),
		fmt.Sprintf("%d", key),
		fmt.Sprintf("%#v", key),
		key.LogValue().String(),
		string(text),
	} {
		if got != mask {
			t.Errorf("got %q, want %q", got, mask)
		}
	}
}

func TestWriteInitrdFails(t *testing.T) {
	t.Parallel()

	_, guest := credentials(t)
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

func TestReadGuestFails(t *testing.T) {
	t.Parallel()

	half := func(data []byte) []byte { return data[:len(data)/2] }

	for name, test := range map[string]struct {
		file   string
		damage func(guest Guest) []byte // nil deletes the file
	}{
		"no host certificate": {hostFile, nil},
		"no certificate":      {clientFile, nil},
		"no key":              {keyFile, nil},
		"broken host":         {hostFile, func(g Guest) []byte { return half(g.HostCertificate) }},
		"the key as host":     {hostFile, func(g Guest) []byte { return g.ClientKey }},
		"broken certificate":  {clientFile, func(g Guest) []byte { return half(g.ClientCertificate) }},
		"broken key":          {keyFile, func(g Guest) []byte { return half(g.ClientKey) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, guest := credentials(t)
			folder := t.TempDir()
			paths := []string{
				file(t, folder, hostFile, guest.HostCertificate),
				file(t, folder, clientFile, guest.ClientCertificate),
				file(t, folder, keyFile, guest.ClientKey),
			}
			// A piece of the key's base64, after its first line's fixed start.
			secret := strings.Split(string(guest.ClientKey), "\n")[2]

			damaged := filepath.Join(folder, test.file)
			check(t, os.Remove(damaged))

			if test.damage != nil {
				file(t, folder, test.file, test.damage(guest))
			}

			read, err := ReadGuest(folder)
			if err == nil || !strings.Contains(err.Error(), damaged) ||
				strings.Contains(err.Error(), secret) || read.ClientKey != nil {
				t.Errorf("error: %v", err)
			}

			gone(t, paths...)
		})
	}
}
