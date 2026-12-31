// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bootfiles

import (
	"bytes"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
)

// BootFolder is the folder of the boot files in the initramfs.
const BootFolder = "guestconn"

// The modes in the archive, with the type of the file, and of the new file.
const (
	folderMode = 0o040700
	fileMode   = 0o100600
	private    = 0o600
)

// Guest is what a workload's boot files carry to its guest. Neither is a secret.
type Guest struct {
	Authorities []byte // PEM. The authorities that the guest trusts.
	WorkloadID  []byte // The SPIFFE ID that the host has to show, on one line with its newline.
}

// New returns the boot files of the guest of the workload with this ID: the authorities of the trust bundle, which is
// JSON in the SPIFFE format, and the workload's ID in the bundle's trust domain.
func New(trustDomain string, trustBundle []byte, workloadID string) (Guest, error) {
	var (
		guest    Guest
		bundle   spiffe.Bundle
		workload spiffe.ID
	)

	domain, err := spiffe.ParseTrustDomain(trustDomain)
	if err == nil {
		bundle, err = spiffe.ParseBundle(domain, trustBundle)
	}

	if err == nil {
		workload, err = spiffe.WorkloadID(domain, workloadID)
	}

	if err != nil {
		return guest, fmt.Errorf("the guest's boot files: %w", err)
	}

	for _, authority := range bundle.Authorities() {
		block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: authority.Raw}
		guest.Authorities = append(guest.Authorities, pem.EncodeToMemory(block)...)
	}

	guest.WorkloadID = []byte(workload.String() + "\n")

	return guest, nil
}

// WriteInitrd copies the initramfs at source to a new file at target, which
// only its user can read, and appends g's files. End it with [DiscardInitrd].
func (g Guest) WriteInitrd(source, target string) (err error) {
	original, err := os.Open(filepath.Clean(source))
	if err != nil {
		return fmt.Errorf("boot files: %w", err)
	}

	defer func() { _ = original.Close() }()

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

	return err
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
	add(path.Join(BootFolder, guestcheck.AuthoritiesFile), fileMode, g.Authorities)
	add(path.Join(BootFolder, guestcheck.WorkloadIDFile), fileMode, g.WorkloadID)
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
// Emptying also frees the space under the file's other names, such as the hard
// link in a VM's folder.
func DiscardInitrd(path string) error {
	err := errors.Join(unlessMissing(os.Truncate(path, 0)), unlessMissing(os.Remove(path)))
	if err != nil {
		return fmt.Errorf("discard the boot files: %w", err)
	}

	return nil
}

// unlessMissing drops the error of a file that isn't there.
func unlessMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}
