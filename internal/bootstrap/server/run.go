// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubpackages"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	"go.tbhb.dev/afakt/internal/app/launch"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/secret"
	signals "go.tbhb.dev/afakt/internal/driver/signals/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	defaultProject    = "project_01kc000000e008000000000001" // The database's migrations add it.
	lockCheckInterval = 15 * time.Second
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
		secret.GitHubPackagesToken:  githubpackages.New(nil, nil),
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

// run is Run with the parts that a test replaces: the store of secret values, the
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

	var database ownership.Acquire // The built-in one has the lock of the folder.

	if cfg.PostgresURL != "" {
		database = postgres.Direct{
			DirectURL: cfg.PostgresDirectURL, URL: cfg.PostgresURL,
			PasswordFile: cfg.PostgresPasswordFile, Log: log,
		}.Acquire
	}

	folder := sqlite.Folder{State: cfg.Folders.Store, Log: log}

	hold, release, err := ownership.Take(ctx, folder.Acquire, database)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	defer release()
	defer catchDumps(ctx, log, cfg.Folders.Store)()

	return runLocked(ctx, log, cfg, hold, values, providers, upstream, images)
}

// runLocked is the part of run that needs the lock. The caller releases it.
func runLocked(
	ctx context.Context, log *slog.Logger, cfg config.Config, hold ownership.Hold,
	values secrets.ValueStore, providers map[secret.Type]secrets.Provider,
	upstream llmupstream.Options, images secrets.Pull,
) error {
	secret, err := webhook.ReadSecret(cfg.WebhookSecretFile)
	if err != nil {
		return err //nolint:wrapcheck // ReadSecret already names the setting.
	}

	store, err := connectStore(ctx, cfg)
	if err != nil {
		// A stop while waiting for the database is a clean one.
		if ctx.Err() != nil {
			return nil
		}

		return fmt.Errorf("server: %w", err)
	}

	defer func() { _ = store.Close() }()

	files, err := databaseFiles(log, cfg, hold.Path)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	service, err := secrets.Start(ctx, log, store, hold.Lock, hold.Sole, values)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}

	homes, refusal := vendortool.PrepareSignIns(ctx, log, cfg.Folders.Store, cfg.PostgresURL != "")
	creator := secrets.NewCreator(service, providers, homes, refusal)
	// The API and the gateway share it, and so the values that it has in memory.
	profiles := llmprofiles.New(store, store, service)
	pull := images.Route(service, defaultProject, cfg.Folders.Cache)

	// Without the lock there's no loss of it to watch, and no secret for a model request.
	if !hold.Sole {
		return runServer(ctx, log, cfg, store, secret, service, creator, profiles, nil, files, pull)
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	onLoss := func() { cancelServe(); creator.CancelRenewals() }
	unwatch := hold.Watch(context.WithoutCancel(ctx), onLoss, lockCheckInterval, log)

	gateway := newGateway(log, profiles, upstream, creator.Refresh)
	err = runServer(
		serveCtx, log, cfg, store, secret, service, creator, profiles, gateway, files, pull,
	)

	return errors.Join(err, unwatch())
}

// catchDumps opens the file for stack dumps in the folder, and writes one at each SIGQUIT
// until the caller calls what it returns. If it can't open the file, it still catches the
// signal, because that would end the server. Without a folder, it does nothing.
func catchDumps(ctx context.Context, log *slog.Logger, folder string) func() {
	if folder == "" {
		return func() {}
	}

	// Logs don't contain paths.
	reason := func(err error) string { return strings.ReplaceAll(err.Error(), folder, "FOLDER") }

	quits, stop := signals.New().Quit() // First, because the watchdog may already ask.
	ended := make(chan struct{})

	var file *os.File

	opened := prepareFolder(ctx, log, "stack dumps", folder)
	if opened == nil {
		file, opened = stackdump.Open(folder, time.Now())
	}

	if opened != nil {
		log.WarnContext(ctx, "the server can't write stack dumps", "error", reason(opened))
	}

	go func() {
		defer close(ended)

		for range quits {
			err := opened
			if err == nil { // Without a file, it would collect the stacks for nothing.
				err = stackdump.Write(file, time.Now())
			}

			// ast-grep-ignore: fault-handling-002 -- The server works without the dump, which only helps to find a cause.
			if err != nil {
				log.WarnContext(ctx, "no stack dump",
					"event", "stack-dump-failed", "error", reason(err))

				continue
			}

			log.InfoContext(ctx, "wrote a stack dump",
				"event", "stack-dump", "file.name", filepath.Base(file.Name()))
		}
	}()

	return func() {
		stop()
		<-ended

		_ = file.Close()
	}
}

// imagePull is the function behind the route for the private image. Without one, there's no route.
type imagePull = func(ctx context.Context, reference string) (digest string, err error)

// runServer takes no gateway from a server without a usable lock on its database.
func runServer(
	ctx context.Context,
	log *slog.Logger,
	cfg config.Config,
	sql postgres.Store,
	secret []byte,
	service *secrets.Service,
	creator *secrets.Creator,
	profiles *llmprofiles.Service,
	gateway *llmgateway.Gateway,
	files *serverfiles.Files,
	pull imagePull,
) error {
	srv, err := temporalserver.Open(
		ctx, cfg.TemporalAddress, cfg.TemporalNamespace, cfg.Version,
	)
	if err != nil {
		return err //nolint:wrapcheck // Open already names what failed in its message.
	}
	defer srv.Stop()

	bus, err := nats.Connect(cfg.NATSURL, cfg.NATSCredsFile)
	if err != nil {
		return fmt.Errorf("start event bus: %w", err)
	}

	defer bus.Stop()

	log = log.With("service", "server", "source", cfg.Source)
	log = log.With("temporal", srv.Address(), "namespace", srv.Namespace())

	checks := httpapi.Checks{}
	checks.Enable("temporal", cfg.TemporalAddress != "", srv.Healthy)
	checks.Enable("postgresql", cfg.PostgresURL != "", sql.Connected)
	checks.Enable("nats", cfg.NATSURL != "", bus.Connected)

	requests := new(httpapi.Requests)
	stopModels := startModels(ctx, log, cfg, gateway, requests, files, checks)
	starter := srv.AgentStarter()
	err = serve(
		ctx, log, cfg, checks, secret, service, creator, profiles, requests, files, pull, starter,
	)

	// First, because ctx goes on when serve fails by itself, and a save can take long.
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

// serve adds no routes for LLM profiles if profiles is nil. It ends when ctx does.
// After SIGHUP, it ends at the first moment without a request.
func serve(
	ctx context.Context, log *slog.Logger, cfg config.Config, checks httpapi.Checks,
	secret []byte, service *secrets.Service, creator *secrets.Creator,
	profiles *llmprofiles.Service, requests *httpapi.Requests, files *serverfiles.Files,
	pull imagePull, starter temporalserver.AgentStarter,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Until stop, more such signals do nothing.
	hangup, stop, heard := signals.New().Hangup(ctx)
	defer stop()

	// Started with nohup, the server outlives its terminal.
	if heard {
		// Once ctx has ended by itself, this changes nothing.
		context.AfterFunc(hangup, func() { requests.Drain(cancel) })
	}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /webhooks/github", webhook.Handler(ctx, log, secret))

	addFileChecks(ctx, checks, cfg, files)
	httpapi.RegisterAPI(ctx, mux, checks)
	httpapi.RegisterSecrets(mux, log, service, os.Geteuid())

	err := httpapi.RegisterNewSecret(ctx, mux, log, creator, defaultProject, os.Geteuid())
	if err != nil {
		return err //nolint:wrapcheck // Has what failed.
	}

	err = registerLaunchRoutes(ctx, mux, log, profiles, starter)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	if pull != nil {
		err = httpapi.RegisterImagePulls(ctx, mux, log, pull, os.Geteuid())
		if err != nil {
			return err //nolint:wrapcheck // As above.
		}
	}

	// The status route has its own mux, because its requests don't count.
	status, routes := http.NewServeMux(), http.NewServeMux()
	httpapi.RegisterStatus(status, log, cfg.Version, requests, os.Geteuid())
	routes.Handle("/api/v1/server", status)
	routes.Handle("/", requests.Count(mux))

	address := net.JoinHostPort(cfg.Server.API, strconv.Itoa(int(cfg.Port)))

	endpoints := []endpoint{{"tcp", address, routes}}

	if cfg.Server.Socket != "" {
		err = prepareSocketFolder(ctx, log, cfg)
		if err != nil {
			return err
		}

		endpoints = append(endpoints, endpoint{unixNetwork, cfg.Server.Socket, routes})
	}

	return serveAll(ctx, log, endpoints, checks, files)
}

func registerLaunchRoutes(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger,
	profiles *llmprofiles.Service, starter temporalserver.AgentStarter,
) error {
	if profiles == nil {
		return nil
	}

	launches := launch.Service{ProjectID: defaultProject, Profiles: profiles, Launches: starter}

	return errors.Join(
		httpapi.RegisterLLMProfiles(ctx, mux, log, defaultProject, profiles, os.Geteuid()),
		httpapi.RegisterAgentLaunches(mux, log, launches, os.Geteuid()),
	)
}

// addFileChecks adds the checks of the server's own files. They use the context of the
// service, because a server that stops deletes its socket, and that's no loss.
func addFileChecks(
	service context.Context, checks httpapi.Checks, cfg config.Config, files *serverfiles.Files,
) {
	for name, needed := range map[string]bool{
		serverfiles.Database: onDisk(cfg), serverfiles.Socket: cfg.Server.Socket != "",
	} {
		if needed {
			checks[name] = func(context.Context) bool { return files.Present(service, name) }
		}
	}
}
