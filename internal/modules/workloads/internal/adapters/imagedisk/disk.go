// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package imagedisk turns a workload image into a read-only EROFS disk. It reads the image from an OCI
// layout and applies its layers in memory, so no file of the image reaches the host's file system.
package imagedisk

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/erofs/go-erofs"
)

const (
	whiteoutPrefix = ".wh."
	opaque         = ".wh..wh..opq" // hides everything that a folder held before
	maxLinks       = 255
	xattrPrefix    = "SCHILY.xattr."

	// The longest name, path and attributes of one entry that the guest's kernel can use.
	maxName, maxPath, maxAttrs = 255, 4095, 65535

	// Limits on one image. One with three coding agents unpacks to about 3 GB. maxBytes bounds the
	// temporary files, the others bound what stays in memory until the disk is written.
	maxBytes   = 8 << 30  // the unpacked layers, and apart from that the sizes of their files
	maxEntries = 200_000  // small files stay in memory, about 1 GB of it at this many
	maxText    = 64 << 20 // names, link targets and attributes together

	// Linux's file type bits, the same on every host.
	charDevice, blockDevice, fifo = 0o020000, 0o060000, 0o010000
)

var errRefused = errors.New("the image can't be applied")

// Layer opens one uncompressed layer. Write reads each layer twice, to its end, and Close reports a
// bad one.
type Layer func() (io.ReadCloser, error)

// tree is the file system of the image while its layers are applied.
type tree struct {
	w                    *erofs.Writer
	entries, text, bytes int64
}

// Write applies the layers in order and writes the disk to out. The same layers give the same
// bytes.
// File contents wait in a temporary file in tempDir.
func Write(out io.WriteSeeker, tempDir string, layers ...Layer) error {
	// A fixed build time, because the clock would change the bytes.
	var image tree

	output := &diskOutput{WriteSeeker: out, failed: false}
	image.w = erofs.Create(output, erofs.WithTempDir(tempDir), erofs.WithBuildTime(0, 0))
	left := int64(maxBytes)

	for number, layer := range layers {
		var size int64

		// Whiteouts go first: they hide only what earlier layers added.
		for _, apply := range []func(*tar.Header, io.Reader) error{image.whiteout, image.add} {
			var err error

			size, err = read(layer, left, apply)
			if err != nil {
				output.failed = true
				_ = image.w.Close() // Closes the spool even when writing the disk fails.

				return fmt.Errorf("layer %d: %w", number, err)
			}
		}

		left -= size
	}

	err := image.w.Close()
	if err != nil {
		return fmt.Errorf("write disk: %w", err)
	}

	return nil
}

// diskOutput lets Close release the spool without writing a disk from failed layers.
type diskOutput struct {
	io.WriteSeeker

	failed bool
}

func (out *diskOutput) Write(data []byte) (int, error) {
	if out.failed {
		return 0, io.ErrClosedPipe
	}

	n, err := out.WriteSeeker.Write(data)

	return n, errors.Join(err)
}

// read passes each entry of a layer to apply, and returns the layer's size, which limit bounds.
func read(layer Layer, limit int64, apply func(*tar.Header, io.Reader) error) (int64, error) {
	content, err := layer()
	if err != nil {
		return 0, fmt.Errorf("open: %w", err)
	}

	bounded := &io.LimitedReader{R: content, N: limit + 1}
	err = walk(tar.NewReader(bounded), apply)

	// Close judges the whole layer, and tar stops before its end.
	_, drainErr := io.Copy(io.Discard, bounded)
	if bounded.N == 0 {
		drainErr = fmt.Errorf("%w: the layers unpack to more than %d bytes",
			errRefused, int64(maxBytes))
	}

	return limit + 1 - bounded.N, errors.Join(err, drainErr, content.Close())
}

func walk(entries *tar.Reader, apply func(*tar.Header, io.Reader) error) error {
	for {
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read entry: %w", err)
		}

		// Before the entry is read or skipped.
		if header.Size > maxBytes {
			return fmt.Errorf("%w: a file is larger than %d bytes", errRefused, int64(maxBytes))
		}

		err = apply(header, entries)
		if err != nil {
			return fmt.Errorf("entry %.200q: %w", header.Name, err)
		}
	}
}

// locate turns a name from a layer into the path that it means in the image. It follows the links
// in the folders as a process inside the image would, so neither a link nor ".." leads outside.
//
//nolint:cyclop // One loop over the components, with a case for each kind.
func (t *tree) locate(name string) (string, error) {
	if len(name) > maxPath {
		return "", fmt.Errorf("%w: a path is longer than %d bytes", errRefused, maxPath)
	}

	name = path.Clean("/" + name)
	done, rest, links := "/", strings.Split(path.Dir(name), "/"), 0

	for len(rest) > 0 {
		next := path.Join(done, rest[0])
		rest = rest[1:]
		info, err := t.w.Stat(next)

		switch {
		case errors.Is(err, fs.ErrNotExist):
			done = next
		case err != nil:
			return "", fmt.Errorf("resolve: %w", err)
		case info.Mode()&fs.ModeSymlink != 0:
			links++

			target, err := t.w.ReadLink(next)
			if err != nil || links > maxLinks {
				return "", errors.Join(fmt.Errorf("%w: can't follow %q", errRefused, next), err)
			}

			if path.IsAbs(target) {
				done = "/"
			}

			rest = append(strings.Split(target, "/"), rest...)
		case !info.IsDir():
			return "", fmt.Errorf("%w: %q is not a folder", errRefused, next)
		default:
			done = next
		}
	}

	return path.Join(done, path.Base(name)), nil
}

// whiteout removes what a whiteout entry hides. Other entries are left to add.
//
//nolint:cyclop // Both kinds of marker end in the same removal.
func (t *tree) whiteout(header *tar.Header, _ io.Reader) error {
	if !strings.HasPrefix(path.Base(header.Name), whiteoutPrefix) {
		return nil
	}

	name, err := t.locate(header.Name)
	if err != nil {
		return err
	}

	folder, base := path.Dir(name), path.Base(name)
	hidden := []string{strings.TrimPrefix(base, whiteoutPrefix)}

	if base == opaque {
		children, err := fs.ReadDir(t.w, folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("list %q: %w", folder, err)
		}

		hidden = nil
		for _, child := range children {
			hidden = append(hidden, child.Name())
		}
	}

	for _, child := range hidden {
		if child == "" || child == "." || child == ".." {
			return fmt.Errorf("%w: the whiteout names no file", errRefused)
		}

		err = t.w.RemoveAll(path.Join(folder, child))
		if err != nil {
			return fmt.Errorf("whiteout: %w", err)
		}
	}

	return nil
}

// charge counts one entry against the limits, and refuses what the disk can't hold.
//
//nolint:cyclop // One case for each limit.
func (t *tree) charge(name string, header *tar.Header) error {
	longest, attrs := 0, 0

	for part := range strings.SplitSeq(name, "/") {
		longest = max(longest, len(part))
	}

	for key, value := range header.PAXRecords {
		if attr, ok := strings.CutPrefix(key, xattrPrefix); ok {
			longest = max(longest, len(attr))
			attrs += len(attr) + len(value)
		}
	}

	if longest > maxName || len(header.Linkname) > maxPath || attrs > maxAttrs {
		return fmt.Errorf("%w: a name, link target or extended attribute is too long", errRefused)
	}

	// The folders that the entry's path brings with it count too.
	for folder := path.Dir(name); folder != "/"; folder = path.Dir(folder) {
		_, err := t.w.Stat(folder)
		if err == nil {
			break
		}

		t.entries++
	}

	t.entries++
	t.text += int64(len(name) + len(header.Linkname) + attrs)

	// A sparse file is larger than what the layer holds of it.
	if t.entries > maxEntries || t.text > maxText || header.Size > maxBytes-t.bytes {
		return fmt.Errorf("%w: the image has too many or too large files", errRefused)
	}

	t.bytes += header.Size

	return nil
}

// add puts one entry into the tree, over whatever an earlier one left there.
//
//nolint:cyclop // Each kind of entry has a rule.
func (t *tree) add(header *tar.Header, content io.Reader) error {
	global := header.Typeflag == tar.TypeXGlobalHeader
	if global || strings.HasPrefix(path.Base(header.Name), whiteoutPrefix) {
		return nil
	}

	name, err := t.locate(header.Name)
	if err == nil {
		err = t.charge(name, header)
	}

	if err != nil {
		return err
	}

	if header.Typeflag == tar.TypeLink {
		target, err := t.locate(header.Linkname)
		if err != nil || target == name {
			return err
		}

		return errors.Join(t.w.RemoveAll(name), t.w.Link(target, name))
	}

	// A folder over a folder keeps what it holds. Anything else replaces what was there.
	info, _ := t.w.Stat(name)
	if info == nil || !info.IsDir() || header.Typeflag != tar.TypeDir {
		err = t.create(name, header, content)
		if err != nil {
			return fmt.Errorf("create: %w", err)
		}
	}

	err = errors.Join(
		t.w.Chmod(name, header.FileInfo().Mode()),
		t.w.Chown(name, header.Uid, header.Gid),
		t.w.Chtimes(name, header.ModTime, header.ModTime),
	)

	for key, value := range header.PAXRecords {
		if attr, ok := strings.CutPrefix(key, xattrPrefix); ok {
			err = errors.Join(err, t.w.Setxattr(name, attr, value))
		}
	}

	return err
}

//nolint:wrapcheck // add wraps what this returns.
func (t *tree) create(name string, header *tar.Header, content io.Reader) error {
	err := t.w.RemoveAll(name) // It refuses the root, which stays a folder.
	if err != nil {
		return fmt.Errorf("replace: %w", err)
	}

	// Linux's file type bits and device number layout, the same on every host.
	//nolint:gosec // Linux's numbers are 32 bits.
	major, minor := uint32(header.Devmajor), uint32(header.Devminor)
	//nolint:mnd // The layout of a device number.
	device := minor&0xff | major<<8 | (minor&^0xff)<<12

	switch header.Typeflag {
	case tar.TypeDir:
		return t.w.Mkdir(name, 0)
	case tar.TypeSymlink:
		return t.w.Symlink(header.Linkname, name)
	case tar.TypeChar:
		return t.w.Mknod(name, charDevice, device)
	case tar.TypeBlock:
		return t.w.Mknod(name, blockDevice, device)
	case tar.TypeFifo:
		return t.w.Mknod(name, fifo, 0)
	case tar.TypeReg, tar.TypeGNUSparse:
		file, err := t.w.Create(name)
		if err != nil {
			return err
		}

		_, err = io.Copy(file, content)

		return errors.Join(err, file.Close())
	default:
		return fmt.Errorf("%w: entry type %q is not supported", errRefused, header.Typeflag)
	}
}
