// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package server owns control plane wiring.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/adapter/inbound/web"
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubapp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubpackages"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/sshkey"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/encrypted"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	"go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/config"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/signals"
	"go.tbhb.dev/afakt/internal/driver/sockets"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/health"
)

const (
	defaultProject    = "project_01kc000000e008000000000001" // The database's migrations add it.
	lockCheckInterval = 15 * time.Second
	streamLimit       = 5 * time.Second
)

// Run returns what starts the server with its resolved configuration. The programs of vendors
// can be in the folder home. If it's empty, they can only be in the system's folders.
func Run(home string) func(context.Context, *slog.Logger, config.Config) error {
	return func(ctx context.Context, log *slog.Logger, cfg config.Config) error {
		var fetcher vmimage.Fetcher

		return run(ctx, log, cfg, secretstore.New(), secretProviders(home), provider(),
			privateImage(log, fetcher))
	}
}

// secretProviders returns the providers of the types that this server can create.
func secretProviders(home string) map[secret.Type]secrets.Provider {
	//nolint:exhaustive // The other types have no provider here yet.
	return map[secret.Type]secrets.Provider{
		secret.AgyLogin:             agylogin.New(agylogin.Agy(home)),
		secret.ClaudeCodeOAuthToken: claudecode.New(claudecode.Claude(home)),
		secret.CodexLogin:           codexlogin.New(codexlogin.Codex(home)),
		secret.GitHubApp:            githubapp.New(),
		secret.GitHubPackagesToken:  githubpackages.New(nil, nil),
		secret.SSHKey:               sshkey.New(),
	}
}

// privateImage downloads afakt's private image with fetcher, and checks who signed it. It
// reports to log.
func privateImage(log *slog.Logger, fetcher vmimage.Fetcher) secrets.Pull {
	fetcher.Reporter = faults.LogReporter{Log: log}

	return secrets.Pull{
		Cache: imagecache.Cache{},
		Images: vmimage.Private{
			Fetcher: fetcher, Verify: releasebundle.VerifyImage,
			Signature: releasebundle.ErrSignature, Root: releasebundle.ErrTrustedRoot,
		},
		Unsupported: local.Unavailable(),
	}
}

// run is Run with the parts that a test replaces: the system's store of secret values, the
// providers that check new ones, the way to the model provider, and the private image.
func run(
	ctx context.Context, log *slog.Logger, cfg config.Config,
	values secrets.ValueStore, providers map[secret.Type]secrets.Provider,
	upstream llmupstream.Options, images secrets.Pull,
) error {
	err := cfg.Server.Validate()
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	folder := sqlite.Folder{State: cfg.Folders.Store, Log: log}
	open := folder.Open

	var database ownership.Acquire // The built-in one has the lock of the folder.

	if cfg.PostgresURL != "" {
		direct := postgres.Direct{
			DirectURL: cfg.PostgresDirectURL, URL: cfg.PostgresURL,
			PasswordFile: cfg.PostgresPasswordFile,
		}
		database, open = direct.Acquire, direct.Open
	}

	hold, release, err := ownership.Take(
		ctx, folder.Acquire, database, cfg.PostgresDirectURL != "", log,
	)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer release()
	defer stackdump.Catch(ctx, log, cfg.Folders.Store, signals.Driver{}.Quit)()

	return runLocked(ctx, log, cfg, hold, open, values, providers, upstream, images)
}

// runLocked is the part of run that needs the lock. The caller releases it.
func runLocked(
	ctx context.Context, log *slog.Logger, cfg config.Config, hold ownership.Hold,
	open func(context.Context) (records.Store, string, error), values secrets.ValueStore,
	providers map[secret.Type]secrets.Provider, upstream llmupstream.Options, images secrets.Pull,
) error {
	// Before the database opens, so that a server with a wrong file changes nothing.
	secret, valuesIn, err := readFiles(cfg, values)
	if err != nil {
		return err
	}

	store, path, err := open(ctx)
	// A stop while waiting for the database is a clean one.
	if err != nil && ctx.Err() != nil {
		return nil
	}

	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = store.Close() }()

	files, err := serverfiles.ForDatabase(log, path, hold.Path)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	service, err := secrets.Start(ctx, log, store, hold.Lock, hold.Sole, valuesIn(store))
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	homes, err := vendortool.PrepareSignIns(ctx, log, cfg.Folders.Store)
	refusal := secrets.Refusal(cfg.PostgresURL != "", cfg.SecretKeyFile != "", err)
	creator := secrets.NewCreator(service, providers, homes, refusal)
	// The API and the gateway share it, and so the values that it has in memory.
	profiles := llmprofiles.New(store, store, service)

	api, err := newAPI(cfg, files)
	if err != nil {
		return err
	}

	api.Secrets, api.Creator, api.Profiles, api.Launches.Profiles = service, creator, profiles, profiles

	enablePull(api, images.Signed(service, defaultProject, cfg.Folders.Cache))
	reports := connectDatabase(ctx, api, cfg.PostgresURL != "", store, files, path)

	// Without the lock there's no loss of it to watch, and no secret for a model request.
	if !hold.Sole {
		return runServer(ctx, log, cfg, secret, creator, nil, files, api, nil)
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	onLoss := func() { cancelServe(); creator.CancelRenewals() }
	unwatch := hold.Watch(context.WithoutCancel(ctx), onLoss, lockCheckInterval, log)

	gateway := newGateway(log, profiles, upstream, creator.Refresh)
	// Only a server that alone holds its database lists and removes workers.
	api.Workers = workers.NewDirectory(store, cfg.Version, reports)
	err = runServer(serveCtx, log, cfg, secret, creator, gateway, files, api, reports)

	return errors.Join(err, unwatch())
}

// readFiles reads the webhook's secret and the key of the secret values from their
// files. It returns what gives the server its store of secret values, once the database
// is open: that database with a key file, and else the system's store.
func readFiles(
	cfg config.Config, system secrets.ValueStore,
) (secret.Bytes, func(records.Store) secrets.ValueStore, error) {
	var none secret.Bytes

	webhookSecret, err := webhook.ReadSecret(cfg.WebhookSecretFile)
	if err != nil {
		return none, nil, fmt.Errorf("server: %w", err)
	}

	if cfg.SecretKeyFile == "" {
		return webhookSecret, func(records.Store) secrets.ValueStore { return system }, nil
	}

	key, err := encrypted.ReadKey(cfg.SecretKeyFile)
	if err != nil {
		return none, nil, fmt.Errorf("server: %w", err)
	}

	values := func(rows records.Store) secrets.ValueStore { return encrypted.New(rows, key) }

	return webhookSecret, values, nil
}

// enablePull lets api pull afakt's private image. signed is nil if this server can't.
func enablePull(api *httpapi.Server, signed *secrets.SignedImages) {
	if signed != nil {
		api.Pull, api.OpenPart = signed.Fetch, signed.Open
	}
}

// connectDatabase connects the API to its records and checks the database. It
// returns what takes the reports of workers, on a server with the lock. Every
// server takes a stop.
func connectDatabase(
	ctx context.Context, api *httpapi.Server, postgres bool, store records.Store,
	files *serverfiles.Files, path string,
) *workers.Service {
	reports := workers.New(store)
	reports.Starts, api.Stops = store, reports
	reports.Reservations = store
	api.ReadWorkload, api.Content = store.ReadWorkload, content.New(store, defaultProject, time.Now)
	api.Checks.Enable("postgresql", postgres, store.Connected)
	api.Checks.Enable(serverfiles.Database, path != "", func(context.Context) bool {
		return files.Present(ctx, serverfiles.Database)
	})

	return reports
}

// newAPI returns the API with its settings and without the services behind it.
func newAPI(cfg config.Config, files *serverfiles.Files) (*httpapi.Server, error) {
	api := new(httpapi.Server)

	api.Version, api.Project, api.Launches.ProjectID = cfg.Version, defaultProject, defaultProject
	api.Launches.CommandImages = domain.CommandImages()
	api.Launches.Repositories = agent.NewRepositories(gitbundle.Repository{})
	api.Host, api.Port = cfg.Server.API, cfg.Port
	api.WebAddresses = cfg.Server.WebListen()
	api.WebhookAddress = cfg.Server.WebhookListen()
	api.Socket, api.Runtime = cfg.Server.Socket, cfg.Folders.Runtime
	api.Requests, api.Checks, api.Files = new(httpapi.Requests), health.Checks{}, files

	var err error

	api.Web, err = web.New(cfg.Server.WebOrigin)
	if err != nil {
		return api, fmt.Errorf("server: %w", err)
	}

	return api, nil
}

// runServer takes no gateway from a server without a usable lock on its database. It
// completes api with what it starts itself.
func runServer(
	ctx context.Context, log *slog.Logger, cfg config.Config, secret secret.Bytes,
	creator *secrets.Creator, gateway supervisorlink.Gateway, files *serverfiles.Files,
	api *httpapi.Server, reports *workers.Service,
) error {
	log = log.With("service", "server", "source", cfg.Source)

	srv, err := temporalserver.Open(
		ctx, cfg.TemporalAddress, cfg.TemporalNamespace, cfg.Version, cfg.Folders.Store, log,
	)
	if err != nil {
		return err
	}
	defer srv.Stop()

	bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile, natsFolder(cfg.Folders.Store))
	if err != nil {
		return fmt.Errorf("start event bus: %w", err)
	}

	defer bus.Stop()

	log = log.With("temporal", srv.Address(), "namespace", srv.Namespace())

	api.Checks.Enable("temporal", cfg.TemporalAddress != "", srv.Healthy)
	api.Checks.Enable("nats", cfg.NATSURL != "", bus.Connected)

	ensureStreams(ctx, log, bus)
	// Only a server with the lock sweeps, and it takes reports then too.
	defer api.Content.Start(ctx, log, bus.Objects(), reports != nil)()

	// Jobs on a timer run only on the server that holds the lock, which alone
	// takes reports.
	if reports != nil {
		defer workers.Watch(ctx, log, reports.Reservations, srv)()
	}

	api.Webhook = webhook.GitHub(log, secret, bus.PublishExternal)
	api.Launches.Launches = srv.AgentStarter()

	models := modelOptions(cfg, api.Requests, files, api.Checks, api.Launches.Repositories)
	models.Reports = reports

	// Without the lock, the server takes no output and sends no input, as it takes
	// no report.
	if reports != nil && api.Content != nil {
		models.Outputs, models.Inputs = api.Content, api.Content
	}

	stopModels := supervisorlink.Start(ctx, log, models, gateway)
	err = api.Serve(ctx, log)

	// First, because ctx goes on when Serve fails by itself, and a save can take long.
	stopModels()

	// The database and its lock stay available until admitted renewals have saved.
	wait, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute+secrets.SaveLimit)
	defer cancel()

	err = errors.Join(err, creator.Shutdown(wait))
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}

// natsFolder is where the embedded NATS keeps its streams. Without a folder of its own,
// the server has none for NATS either.
func natsFolder(store string) string {
	if store == "" {
		return ""
	}

	return filepath.Join(store, "nats")
}

// A failure of either stream leaves the rest of the server available.
func ensureStreams(ctx context.Context, log *slog.Logger, bus nats.Bus) {
	failed := bus.EnsureStreams(ctx, streamLimit)
	if failed.Events != nil {
		const message = "the stream for external events isn't set up: webhooks may not become " +
			"events until you repair the cause and restart the server"

		log.ErrorContext(ctx, message, "error", failed.Events)
	}

	if failed.Content != nil {
		const message = "the server can't store workload content: check the AFAKT_CONTENT " +
			"bucket and its JetStream permissions and storage, then restart the server"

		log.ErrorContext(ctx, message, "error", failed.Content)
	}

	failed.Report(ctx, faults.LogReporter{Log: log})
}

// modelOptions say where the server takes model requests from local workloads, and the
// parts of other adapters that the listener uses.
func modelOptions(
	cfg config.Config, requests *httpapi.Requests, files *serverfiles.Files, checks health.Checks,
	repositories supervisorlink.Repositories,
) supervisorlink.Options {
	return supervisorlink.Options{
		Enabled: cfg.ModelsEnabled(), Path: cfg.Folders.Link, API: cfg.Server.Socket,
		Key: serverfiles.ModelSocket, Validate: config.CheckModelSocket,
		Own: sockets.SameUser, Listen: sockets.Listen,
		Add: files.Add, Present: files.Present, Count: requests.Count, Checks: checks,
		Repositories: repositories, Reports: nil, Outputs: nil, Inputs: nil,
		AdmitReport: requests.AdmitReport,
	}
}

// provider connects to public addresses alone, as a workload's own egress does.
func provider() llmupstream.Options {
	var policy egress.Config // Its zero value is the strictest.

	return llmupstream.Strict(egress.New(policy).Dial)
}

// newGateway returns what answers model requests with the secrets of profiles.
func newGateway(
	log *slog.Logger, profiles *llmprofiles.Service, upstream llmupstream.Options,
	renewer llmgateway.Renewer,
) *llmgateway.Gateway {
	forwarder := llmgateway.NewForwarder(llmupstream.New(upstream), log,
		llmgateway.Timeout(faults.LogReporter{Log: log}, time.Now))

	return llmgateway.NewGateway(profiles, forwarder, defaultProject, renewer)
}
