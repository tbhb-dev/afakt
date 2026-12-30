// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package githubapp takes the private key of a GitHub App. It can't ask GitHub about one yet.
package githubapp

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const minRSABits = 2048

// Provider creates github-app secrets.
type Provider struct{}

var _ secrets.Provider = (*Provider)(nil)

// New returns a provider for github-app secrets.
func New() *Provider { return new(Provider) }

// Complete keeps the data as it is, if the key is one RSA private key as PEM, in PKCS #1 or
// PKCS #8, without a passphrase. The schema has checked the App's ID.
func (*Provider) Complete(data secret.Data) (secret.Result, error) {
	var result secret.Result

	err := checkKey(data.Text(secret.GitHubApp.Field()))
	if err != nil {
		return result, err
	}

	result.Data = data

	return result, nil
}

// Check always fails, so only a request that skips the check can save a key.
func (*Provider) Check(context.Context, string, secret.Data) (secret.Account, error) {
	return secret.Account{Name: "", Expires: time.Time{}}, &secret.Error{
		Code:   secret.CheckFailed,
		Detail: "afakt can't check the key of a GitHub App yet",
	}
}

// checkKey drops the parser's error, which can name what's in the input.
func checkKey(text string) error {
	const (
		notOneKey = "give one RSA private key as PEM, and nothing else"
		locked    = "the key has a passphrase, so give one without it"
	)

	block, ok := secret.PEMBlock(text)
	if !ok {
		return refused(notOneKey)
	}

	var (
		key any
		err error
	)

	switch {
	case block.Type == "ENCRYPTED PRIVATE KEY",
		strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED"):
		return refused(locked)
	case block.Type == "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case block.Type == "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	default:
		return refused(notOneKey)
	}

	private, isRSA := key.(*rsa.PrivateKey)

	switch {
	case err != nil || !isRSA:
		return refused("this isn't an RSA private key that afakt can read")
	case private.N.BitLen() < minRSABits:
		return refused("an RSA key needs at least 2,048 bits")
	}

	return nil
}

func refused(rule string) error {
	return &secret.Error{Code: secret.ValueInvalid, Detail: "privateKey: " + rule}
}
