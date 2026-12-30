// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted

//nolint:depguard // AES-256-GCM of the standard library encrypts the secret values.
import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/driver/files"
)

const (
	keySize = 32 // For AES-256.
	// fileLimit is more than a key file needs.
	fileLimit = 1024
	// idPurpose says what the hash of a key is for, so that it equals no other hash of it.
	idPurpose = "afakt secret store key ID\x00"
	idSize    = 8
)

var (
	errFolder       = errors.New("it's a folder, and not a file")
	errOpenToOthers = errors.New(
		"users outside its owner and group can read or write it: run chmod o-rw on it",
	)
	errNotBase64 = errors.New("it isn't base64: make a key with openssl rand -base64 32")
	errKeyLength = errors.New(
		"the key doesn't have 32 bytes: make one with openssl rand -base64 32",
	)
)

// Key encrypts and opens the values of a store.
type Key struct {
	aead cipher.AEAD
	id   string
}

// ReadKey reads the key from the file at path: 32 random bytes in base64, with or
// without one line break at the end. Its errors name the path, and have nothing of
// the file's content.
func ReadKey(path string) (Key, error) {
	raw, err := readKeyFile(path)
	if err != nil {
		return Key{}, fmt.Errorf("AFAKT_SECRET_KEY_FILE: %s: %w", path, err)
	}

	block, err := aes.NewCipher(raw)
	if err != nil {
		return Key{}, fmt.Errorf("AFAKT_SECRET_KEY_FILE: %w", err)
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return Key{}, fmt.Errorf("AFAKT_SECRET_KEY_FILE: %w", err)
	}

	sum := sha256.Sum256(append([]byte(idPurpose), raw...))

	return Key{aead: aead, id: hex.EncodeToString(sum[:idSize])}, nil
}

func readKeyFile(path string) ([]byte, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("can't open it: %w", err)
	}

	defer func() { _ = file.Close() }()

	// Of the opened file, and so of the target of a link, as Kubernetes mounts one.
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("can't inspect it: %w", err)
	}

	if info.IsDir() {
		return nil, errFolder
	}

	if files.OpenToOthers(info) {
		return nil, errOpenToOthers
	}

	text, err := io.ReadAll(io.LimitReader(file, fileLimit+1))
	if err != nil {
		return nil, fmt.Errorf("can't read it: %w", err)
	}

	if len(text) > fileLimit {
		return nil, errKeyLength
	}

	return decodeKey(text)
}

func decodeKey(text []byte) ([]byte, error) {
	if line, ok := bytes.CutSuffix(text, []byte("\n")); ok {
		text = bytes.TrimSuffix(line, []byte("\r"))
	}

	// The decoder would skip other line breaks.
	if bytes.ContainsAny(text, "\r\n") {
		return nil, errNotBase64
	}

	raw, err := base64.StdEncoding.Strict().DecodeString(string(text))
	if err != nil {
		return nil, errNotBase64
	}

	if len(raw) != keySize {
		return nil, errKeyLength
	}

	return raw, nil
}
