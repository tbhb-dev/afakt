// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// The largest window that zstd's own tool uses without a flag to allow more.
const zstdWindow = 128 << 20

type blobReader struct {
	ctx              context.Context //nolint:containedctx // Read has no parameter for it.
	file             *os.File
	packed           io.Reader // the file, as far as one byte past the size that it should have
	stream           io.ReadCloser
	sum, unpackedSum hash.Hash
	size             counter
	desc             ocispec.Descriptor
	diffID           string
}

type counter int64

func (c *counter) Write(p []byte) (int, error) {
	*c += counter(len(p))

	return len(p), nil
}

// Blob is the layer in the file at name, which desc describes and whose uncompressed content has
// the digest diffID. It unpacks gzip and zstd as it reads, and Close reports a file or content that
// has another digest or size.
func Blob(ctx context.Context, name string, desc ocispec.Descriptor, diffID string) Layer {
	return func() (io.ReadCloser, error) {
		file, err := os.Open(name) //nolint:gosec // The caller's file.
		if err != nil {
			return nil, errors.Join(err)
		}

		blob := &blobReader{ctx, file, nil, nil, sha256.New(), sha256.New(), 0, desc, diffID}
		blob.packed = io.TeeReader(io.LimitReader(file, desc.Size+1),
			io.MultiWriter(blob.sum, &blob.size))

		blob.stream, err = decompress(desc.MediaType, blob.packed)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("%s: %w", desc.Digest, err), file.Close())
		}

		return blob, nil
	}
}

//nolint:wrapcheck // Blob wraps what this returns.
func decompress(mediaType string, packed io.Reader) (io.ReadCloser, error) {
	switch {
	case strings.HasSuffix(mediaType, "gzip"):
		return gzip.NewReader(packed)
	case strings.HasSuffix(mediaType, "zstd"):
		decoder, err := zstd.NewReader(packed,
			zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(zstdWindow))
		if err != nil {
			return nil, err
		}

		return decoder.IOReadCloser(), nil
	case strings.HasSuffix(mediaType, "tar"):
		return io.NopCloser(packed), nil
	default:
		return nil, fmt.Errorf("%w: layer type %q is not supported", errRefused, mediaType)
	}
}

//nolint:wrapcheck // A reader passes io.EOF on as it is.
func (b *blobReader) Read(into []byte) (int, error) {
	err := b.ctx.Err()
	if err != nil {
		return 0, err
	}

	n, err := b.stream.Read(into)
	b.unpackedSum.Write(into[:n])

	return n, err
}

func (b *blobReader) Close() error {
	// What the decompressor left is part of the blob too.
	_, err := io.Copy(io.Discard, b.packed)

	packed, unpacked := fmt.Sprintf("sha256:%x", b.sum.Sum(nil)),
		fmt.Sprintf("sha256:%x", b.unpackedSum.Sum(nil))
	if int64(b.size) != b.desc.Size || packed != b.desc.Digest.String() || unpacked != b.diffID {
		err = errors.Join(err,
			fmt.Errorf("%w: layer %s doesn't match its digest or size", errRefused, b.desc.Digest))
	}

	return errors.Join(err, b.stream.Close(), b.file.Close())
}
