// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sshkey takes an SSH private key. Everything about one can be checked here.
package sshkey

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"errors"
	"time"

	"golang.org/x/crypto/ssh"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const minRSABits = 2048

// Provider creates ssh-key secrets.
type Provider struct{}

var (
	_ secrets.Provider = (*Provider)(nil)
	_ error            = (*ssh.PassphraseMissingError)(nil) // Tells errortype how it's used.
)

// New returns a provider for ssh-key secrets.
func New() *Provider { return new(Provider) }

// Complete keeps the key as it is, if it's one private key in OpenSSH's format, without a
// passphrase, of a type that afakt takes.
func (*Provider) Complete(data secret.Data) (secret.Result, error) {
	var result secret.Result

	err := checkKey(data.Text(secret.SSHKey.Field()))
	if err != nil {
		return result, err
	}

	result.Data = data

	return result, nil
}

// Check is Complete's check again, because nobody else has to say anything about a key.
func (p *Provider) Check(
	_ context.Context, _ string, data secret.Data,
) (secret.Account, error) {
	_, err := p.Complete(data)

	return secret.Account{Name: "", Expires: time.Time{}}, err
}

// checkKey drops the parser's error, which can name what's in the input.
func checkKey(text string) error {
	block, ok := secret.PEMBlock(text)
	if !ok || block.Type != "OPENSSH PRIVATE KEY" {
		return refused("give one private key in OpenSSH's format, and nothing else")
	}

	key, err := ssh.ParseRawPrivateKey([]byte(text))
	if _, locked := errors.AsType[*ssh.PassphraseMissingError](err); locked {
		return refused("the key has a passphrase, so make one without it")
	}

	if err != nil {
		return refused("this isn't an Ed25519, ECDSA, or RSA key that afakt can read")
	}

	switch key := key.(type) {
	case *ed25519.PrivateKey, *ecdsa.PrivateKey:
		return nil
	case *rsa.PrivateKey:
		if key.N.BitLen() < minRSABits {
			return refused("an RSA key needs at least 2,048 bits")
		}

		return nil
	}

	return refused("the key has to be Ed25519, ECDSA, or RSA")
}

func refused(rule string) error {
	return &secret.Error{Code: secret.ValueInvalid, Detail: "privateKey: " + rule}
}
