// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup connects the afaktup commands with this system.
package afaktup

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/bundlefetch"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasebundle"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasefeed"
	app "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/check"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/install"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service/disable"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/service/enable"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktup/update"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	services "go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

// commandLimit bounds a command apart from its download, and again after it.
const commandLimit = 10 * time.Minute

var errScheduleWaits = errors.New("unattended updates in afaktup-next wait for the switch")

// Deps supplies the process and optional test overrides for afaktup. Without List,
// the published release list is used, whatever else is set.
type Deps struct {
	Process   cli.Process
	List      string            // The address of the signed list.
	Root      []byte            // The list's first root file.
	Transport http.RoundTripper // Nil is the default one.
	Verifier  app.Verifier      // Nil checks for the signature of afakt's release workflow.
	Limit     time.Duration     // Ten minutes when zero.
}

// Module holds the wired command options for one invocation of afaktup.
type Module struct {
	check   check.Options
	install install.Options
	update  update.Options
	service service.Options
	expired *func() bool
	connect func() (app.Updater, error)
}

// New prepares the afaktup commands without reading the environment or home folder.
func New(deps Deps) (*Module, error) {
	// expired says whether the newest limit has ended what it bounded.
	expired := func() bool { return false }
	limit := func(ctx context.Context) (context.Context, context.CancelFunc) {
		part, stop := context.WithTimeout(ctx, cmp.Or(deps.Limit, commandLimit))
		expired = func() bool { return errors.Is(part.Err(), context.DeadlineExceeded) }

		return part, stop
	}

	source := deps
	if source.List == "" {
		list, root := releasefeed.Published()
		source.List, source.Root = list, root
		source.Transport, source.Verifier = nil, nil
	}

	process := deps.Process
	notice := notices{stderr: process.Stderr}
	module := new(Module)
	module.expired = &expired
	module.connect = func() (app.Updater, error) {
		return buildUpdater(source, process.LookupEnv, notice, limit)
	}

	module.check = check.Options{
		Stdout: process.Stdout,
		Getenv: process.Getenv,
		Run:    run(module.connect, app.Updater.Check),
	}
	module.install = install.Options{
		Stdout: process.Stdout,
		Run:    run(module.connect, app.Updater.Install),
	}
	module.update = update.Options{
		Stdout: process.Stdout,
		Run:    run(module.connect, app.Updater.Update),
	}
	module.service = service.Options{
		Enable: enable.Options{
			Stderr: process.Stderr,
			Run:    func(context.Context) (string, error) { return "", errScheduleWaits },
		},
		Disable: disable.Options{
			Run: run(module.connect, app.Updater.DisableUpdater),
		},
	}

	return module, nil
}

// RegisterCLI adds the afaktup commands and returns the check command's output flags.
func (m *Module) RegisterCLI(root *cobra.Command) *cli.OutputFlags {
	checkCmd, output := check.NewCmdCheck(m.check)
	root.AddCommand(
		checkCmd,
		install.NewCmdInstall(m.install),
		service.NewCmdService(m.service),
		update.NewCmdUpdate(m.update),
	)

	return output
}

// Expired reports whether the command's own ten-minute limit ended its last step.
func (m *Module) Expired() bool {
	return m.expired != nil && *m.expired != nil && (*m.expired)()
}

func buildUpdater(
	source Deps,
	environment programs.Lookup,
	notice app.Notices,
	limit func(context.Context) (context.Context, context.CancelFunc),
) (app.Updater, error) {
	driver := installation.NextDriver(programs.New())

	folders, err := driver.Folders(environment)
	if err != nil {
		return app.Updater{}, errors.Join(err)
	}

	inst := installation.New(folders, driver)
	path, _ := environment("PATH")

	verifier := source.Verifier
	if verifier == nil {
		verifier = releasebundle.New(inst.TrustDir())
	}

	return app.Updater{
		Releases: releasefeed.Feed{
			Folder: inst.ReleasesDir(),
			List:   source.List, Root: source.Root, Transport: source.Transport,
		},
		Bundles:  bundlefetch.Fetcher{Transport: source.Transport},
		Verifier: verifier, Installation: inst, State: inst.Record(), Notices: notice,
		Schedule: installation.Schedule{Installation: inst, Services: services.New()},
		Platform: driver.Platform(), Path: path, Now: time.Now,
		Limit: limit,
	}, nil
}

// run connects afaktup for one command. Only a command that needs the environment reads it.
func run[T any](
	connect func() (app.Updater, error),
	command func(app.Updater, context.Context) (T, error),
) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		connected, err := connect()
		if err != nil {
			var none T

			return none, errors.Join(err)
		}

		return command(connected, ctx)
	}
}
