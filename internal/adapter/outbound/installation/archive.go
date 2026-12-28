// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/program"
)

const (
	// maxUnpacked is far more than a bundle ever holds.
	maxUnpacked = 1 << 30

	// A tar archive consists of blocks, and ends with two empty ones.
	tarBlock  = 512
	endMarker = 2 * tarBlock

	unpackedMode, programMode, textMode, anyRun = 0o700, 0o755, 0o644, 0o111
)

var (
	errArchive = errors.New("not a bundle of afakt")

	// fileName is a plain name on every system. Windows drops a dot at the end.
	fileName = regexp.MustCompile(`^[A-Za-z]([A-Za-z0-9._-]{0,62}[A-Za-z0-9_-])?$`)
)

// Unpack writes the files of a bundle into folder, which it makes. It takes every
// file, because a later release may hold more programs. Only regular files with
// plain names pass, so nothing can lead elsewhere. The lock file that
// [program.Hold] needs comes last. After an error, delete the folder.
func Unpack(archive io.Reader, folder string) error {
	zipped, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("%w: %w", errArchive, err)
	}

	err = os.Mkdir(folder, unpackedMode)
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}

	root, err := os.OpenRoot(folder)
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}

	defer func() { _ = root.Close() }()

	// The limit covers the whole stream, with whatever follows the last file.
	stream := &io.LimitedReader{R: zipped, N: maxUnpacked + 1}

	err = extract(stream, root)
	if err == nil {
		// Only at its end does gzip compare the checksum.
		_, err = io.Copy(io.Discard, stream)
	}

	switch {
	case stream.N == 0:
		return fmt.Errorf("%w: it unpacks to more than %d bytes", errArchive, maxUnpacked)
	case err != nil:
		return fmt.Errorf("unpack: %w", err)
	}

	//nolint:wrapcheck // It says what it does.
	return atomicfile.Create(filepath.Join(folder, program.InUse))
}

func extract(stream *io.LimitedReader, root *os.Root) error {
	reader := tar.NewReader(stream)
	// In lower case, because on macOS and Windows a file has its name in any case.
	taken := map[string]bool{program.InUse: true}

	// next is what stream has left where the next header starts.
	for next := stream.N; ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			// The reader also accepts an archive that stops after any whole file.
			if next-stream.N != endMarker || len(taken) == 1 {
				return fmt.Errorf("%w: %w", errArchive, io.ErrUnexpectedEOF)
			}

			return nil
		}

		if err != nil {
			return fmt.Errorf("%w: %w", errArchive, err)
		}

		name := strings.ToLower(header.Name)
		if !plain(header) || taken[name] {
			return fmt.Errorf("%w: unexpected entry %.200q", errArchive, header.Name)
		}

		taken[name] = true

		err = write(root, header, reader)
		if err != nil {
			return fmt.Errorf("%s: %w", header.Name, err)
		}

		next = stream.N - (-header.Size & (tarBlock - 1))
	}
}

// plain reports whether an entry is a regular file with a plain name, in the only
// format that the packer writes. That one has no sparse files, which unpack to more
// than their part of the stream.
func plain(header *tar.Header) bool {
	return header.Format == tar.FormatUSTAR && header.Typeflag == tar.TypeReg &&
		fileName.MatchString(header.Name)
}

// write makes a new file that is on the disk when it returns.
func write(root *os.Root, header *tar.Header, content io.Reader) error {
	mode := os.FileMode(textMode)
	if header.Mode&anyRun != 0 {
		mode = programMode
	}

	file, err := root.OpenFile(header.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return errors.Join(err)
	}

	_, err = io.Copy(file, content)

	// The umask may have taken bits away.
	return errors.Join(err, file.Chmod(mode), file.Sync(), file.Close())
}
