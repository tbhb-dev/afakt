// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktrelease connects the afakt-release commands with the release list signer.
package afaktrelease

import (
	"io/fs"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releaselist"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/list"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/list/publish"
	listrenew "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/list/renew"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root/create"
	rootrenew "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root/renew"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Deps supplies the process for afakt-release.
type Deps struct {
	Process cli.Process
}

// Module holds the wired command options for one invocation of afakt-release.
type Module struct {
	list list.Options
	root root.Options
}

// New prepares the afakt-release commands without reading keys or files.
func New(deps Deps) (*Module, error) {
	process := deps.Process
	signer := releaselist.Signer{Now: time.Now}
	pipe := isPipe(process.Stdout)

	return &Module{
		list: list.Options{
			Publish: publish.Options{
				Dir: "", Root: "", Release: "", Platforms: nil,
				Stdout: process.Stdout, Stderr: process.Stderr, Getenv: process.Getenv,
				Run: func(opts publish.Options) error {
					return runPublish(signer.WithPlatforms(opts.Platforms), opts)
				},
			},
			Renew: listrenew.Options{
				Dir: "", Root: "", PreviousRoot: "", Platforms: nil,
				Stdout: process.Stdout, Stderr: process.Stderr, Getenv: process.Getenv,
				Run: func(opts listrenew.Options) error {
					return runRenew(signer.WithPlatforms(opts.Platforms), opts)
				},
			},
		},
		root: root.Options{
			Create: create.Options{
				Root: "", Stdout: process.Stdout, Pipe: pipe,
				Run: func(opts create.Options) error { return runCreate(signer, opts) },
			},
			Renew: rootrenew.Options{
				Root: "", ReplaceOnlineKey: false, Pipe: pipe,
				Stdout: process.Stdout, Getenv: process.Getenv,
				Run: func(opts rootrenew.Options) error { return runRenewRoot(signer, opts) },
			},
		},
	}, nil
}

// RegisterCLI adds the list and root namespaces to the program.
func (m *Module) RegisterCLI(cmd *cobra.Command) {
	cmd.AddCommand(
		list.NewCmdList(m.list),
		root.NewCmdRoot(m.root),
	)
}

// isPipe reports whether out is a named pipe. A pipe leaves no copy of private keys
// behind, unlike a file or a terminal, and /dev/null and a closed output would lose them.
func isPipe(out any) bool {
	file, ok := out.(interface{ Stat() (fs.FileInfo, error) })
	if !ok {
		return false
	}

	info, err := file.Stat()

	return err == nil && info != nil && info.Mode()&fs.ModeNamedPipe != 0
}
