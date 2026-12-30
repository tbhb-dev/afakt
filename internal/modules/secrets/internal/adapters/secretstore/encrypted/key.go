// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	keySize = 32 // For AES-256.
	// idPurpose says what the hash of a key is for, so that it equals no other hash of it.
	idPurpose      = "afakt secret store key ID\x00"
	idSize         = 8
	keyFileSetting = "AFAKT_NEXT_SECRETS_KEY_FILE (--secrets-key-file)"
)

var (
	errNotBase64 = errors.New("it isn't base64: make a key with openssl rand -base64 32")
	errKeyLength = errors.New("it doesn't have 32 bytes: make a key with openssl rand -base64 32")
)

// Key encrypts and opens the values of a store.
type Key struct {
	aead cipher.AEAD
	id   string
}

// ReadKey reads the key from the file at path: 32 random bytes in base64. Its errors
// name the path, and have nothing of the file's content.
func ReadKey(path string) (Key, error) {
	raw, err := readKeyFile(path)
	if err != nil {
		return Key{}, fmt.Errorf("%s: %s: %w", keyFileSetting, path, err)
	}

	block, err := aes.NewCipher(raw)
	if err != nil {
		return Key{}, fmt.Errorf("%s: %w", keyFileSetting, err)
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return Key{}, fmt.Errorf("%s: %w", keyFileSetting, err)
	}

	sum := sha256.Sum256(append([]byte(idPurpose), raw...))

	return Key{aead: aead, id: hex.EncodeToString(sum[:idSize])}, nil
}

func readKeyFile(path string) ([]byte, error) {
	text, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("can't read it: %w", err)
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
