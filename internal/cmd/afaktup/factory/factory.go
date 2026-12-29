// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies dependencies for afaktup commands.
package factory

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/domain/release"
)

// Factory holds dependencies for one invocation.
type Factory struct {
	Stdout, Stderr io.Writer
	Version        string
	Getenv         func(string) string
	Check          func(context.Context) (release.Status, error)
	Install        func(context.Context) (string, error)
	Update         func(context.Context) (string, error)
	EnableUpdater  func(context.Context) (string, error)
	DisableUpdater func(context.Context) (string, error)
}
