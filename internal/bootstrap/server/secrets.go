// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubpackages"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	defaultProject    = "project_01kc000000e008000000000001" // The database's migrations add it.
	lockCheckInterval = 15 * time.Second
)

// secretProviders returns the providers of the types that this server can create.
func secretProviders() map[secret.Type]secrets.Provider {
	home, _ := os.UserHomeDir() // Without one, a vendor's tool can only be in the system's folders.

	//nolint:exhaustive // The other types have no provider here yet.
	return map[secret.Type]secrets.Provider{
		secret.AgyLogin:             agylogin.New(agylogin.Agy(home)),
		secret.ClaudeCodeOAuthToken: claudecode.New(claudecode.Claude(home)),
		secret.CodexLogin:           codexlogin.New(codexlogin.Codex(home)),
		secret.GitHubPackagesToken:  githubpackages.New(nil, nil),
	}
}
