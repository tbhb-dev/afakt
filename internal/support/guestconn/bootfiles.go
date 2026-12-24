// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// BootFolder is the folder of the boot files in the initramfs.
const BootFolder = "guestconn"

// The boot files in BootFolder.
const (
	hostFile   = "host.der"
	clientFile = "client.pem"
	keyFile    = "client.key"
)

// The modes in the archive, with the type of the file.
const (
	folderMode = 0o040700
	fileMode   = 0o100600
)

// WriteInitrd copies the initramfs at source to a new file at target, which
// only its user can read, and appends g's files. The target holds the guest's
// key, so end it with [DiscardInitrd].
func (g Guest) WriteInitrd(source, target string) (err error) {
	original, err := os.Open(filepath.Clean(source))
	if err != nil {
		return fmt.Errorf("boot files: %w", err)
	}

	defer func() { _ = original.Close() }()

	const private = 0o600

	file, err := os.OpenFile(filepath.Clean(target), os.O_WRONLY|os.O_CREATE|os.O_EXCL, private)
	if err != nil {
		return fmt.Errorf("boot files: %w", err)
	}

	defer func() {
		err = errors.Join(err, file.Close())
		if err != nil {
			err = fmt.Errorf("boot files: %w", errors.Join(err, DiscardInitrd(target)))
		}
	}()

	copied, err := io.Copy(file, original)
	if err == nil {
		// Linux finds an uncompressed archive only at a multiple of 4 bytes.
		_, err = file.Write(append(padding(copied), g.archive()...))
	}

	return err //nolint:wrapcheck // The deferred function wraps it.
}

// archive is a cpio archive of g's files, in the format "newc".
func (g Guest) archive() []byte {
	var out bytes.Buffer

	inode := 0
	add := func(name string, mode int, data []byte) {
		inode++
		// The magic, and then in hex: inode, mode, owner and group, links, time,
		// size, four device numbers, length of the name with its zero, checksum.
		_, _ = fmt.Fprintf(&out, "070701%08X%08X%016X%08X%08X%08X%032X%08X%08X%s\x00",
			inode, mode, 0, 1, 0, len(data), 0, len(name)+1, 0, name)
		out.Write(padding(int64(out.Len())))
		out.Write(data)
		out.Write(padding(int64(out.Len())))
	}

	add(BootFolder, folderMode, nil)
	add(path.Join(BootFolder, hostFile), fileMode, g.HostCertificate)
	add(path.Join(BootFolder, clientFile), fileMode, g.ClientCertificate)
	add(path.Join(BootFolder, keyFile), fileMode, g.ClientKey)
	add("TRAILER!!!", 0, nil)

	return out.Bytes()
}

// padding is the zeros that bring size bytes to a multiple of 4.
func padding(size int64) []byte {
	const alignment = 4

	return make([]byte, -size&(alignment-1))
}

// DiscardInitrd empties the file and deletes it. A missing file is no error.
//
// Emptying also ends the content under the file's other names, such as a hard
// link. Neither step erases the data from the storage. A caller records an
// error, without the file's content, and calls again at teardown.
func DiscardInitrd(path string) error {
	err := errors.Join(unlessMissing(os.Truncate(path, 0)), unlessMissing(os.Remove(path)))
	if err != nil {
		return fmt.Errorf("discard the boot files: %w", err)
	}

	return nil
}

// ReadGuest reads the files in folder and deletes them, also after an error. An
// error names the file and holds no byte of the key.
func ReadGuest(folder string) (Guest, error) {
	host := filepath.Join(folder, hostFile)
	client := filepath.Join(folder, clientFile)
	key := filepath.Join(folder, keyFile)

	guest, err := readGuest(host, client, key)

	err = errors.Join(err, unlessMissing(os.Remove(host)),
		unlessMissing(os.Remove(client)), unlessMissing(os.Remove(key)))
	if err != nil {
		return Guest{}, fmt.Errorf("boot files: %w", err)
	}

	return guest, nil
}

func readGuest(host, client, key string) (Guest, error) {
	var (
		guest                        Guest
		errHost, errClient, errOfKey error
	)

	guest.HostCertificate, errHost = os.ReadFile(filepath.Clean(host))
	guest.ClientCertificate, errClient = os.ReadFile(filepath.Clean(client))
	guest.ClientKey, errOfKey = os.ReadFile(filepath.Clean(key))

	err := errors.Join(errHost, errClient, errOfKey)
	if err != nil {
		return guest, err
	}

	_, err = x509.ParseCertificate(guest.HostCertificate)
	if err != nil {
		return guest, fmt.Errorf("%s: %w", host, err)
	}

	_, err = tls.X509KeyPair(guest.ClientCertificate, guest.ClientKey)
	if err != nil {
		return guest, fmt.Errorf("%s with %s: %w", client, key, err)
	}

	return guest, nil
}

// unlessMissing drops the error of a file that isn't there.
func unlessMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}
