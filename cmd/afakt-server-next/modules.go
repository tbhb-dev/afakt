// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	agentsapi "go.tbhb.dev/afakt/internal/httpapi/agents"
	modelsapi "go.tbhb.dev/afakt/internal/httpapi/models"
	secretsapi "go.tbhb.dev/afakt/internal/httpapi/secrets"
	workflowsapi "go.tbhb.dev/afakt/internal/httpapi/workflows"
	agentsserver "go.tbhb.dev/afakt/internal/modules/agents/afaktserver"
	auditserver "go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	forgeserver "go.tbhb.dev/afakt/internal/modules/forge/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/github"
	githubserver "go.tbhb.dev/afakt/internal/modules/github/afaktserver"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/models"
	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/projects"
	projectsserver "go.tbhb.dev/afakt/internal/modules/projects/afaktserver"
	secretsactions "go.tbhb.dev/afakt/internal/modules/secrets/actions"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsactions "go.tbhb.dev/afakt/internal/modules/workloads/actions"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	natsDirName     = "nats"
	modelsLinkRoute = "POST /v1/llm/requests"
)

type runnerFunc func(context.Context) error

// moduleDeps is what modules receive when wired into the server.
type moduleDeps struct {
	log           *slog.Logger
	db            *database.DB
	hold          ownership.Hold
	bus           nats.Bus
	temporal      client.Client
	registry      worker.Registry // Of the server's worker, for a module's RegisterTemporal.
	apiMux        *http.ServeMux
	linkMux       *http.ServeMux
	health        health.Registry
	secretKeyFile string
	github        github.Config
	folder        string
	home          string
	version       string
	telemetry     *telemetry.Providers // Nil without a collector.
	server        serverSettings
	// models changes what the gateway for model requests gets, which only a test
	// does. It's nil otherwise.
	models func(*modelsserver.Deps) //exhaustruct:optional
	// now is the clock of the authority, of joins and of the worker API's proofs.
	now func() time.Time
	// vouchClock is the clock of the 24 hours for which a supervisor renews without
	// its worker. A test moves it alone, because the check of a token's own times
	// reads the computer's clock, so a token can't be signed hours away from it.
	vouchClock func() time.Time
	// standIn changes what the module of workloads gets, such as what it reaches on the
	// internet, in a test of the whole program. Nil changes nothing.
	standIn func(*workloadsserver.Deps)
}

// moduleStarter starts a module before listeners open. When a later start fails,
// stop runs in reverse order with a canceled context.
type moduleStarter struct {
	start runnerFunc
	stop  runnerFunc
}

// moduleHooks returns work that runs before listeners open, streaming link routes,
// and work that runs beside listeners until shutdown.
type moduleHooks struct {
	starts      []moduleStarter
	runners     []runnerFunc
	linkStreams []string
	// apiLimits has the API routes whose bodies can be over the usual limit.
	apiLimits map[string]int64 //exhaustruct:optional
	// workerAPI and workloadAPI are what the addresses for workers and for
	// supervisors serve. Both are nil without the origins.
	workerAPI   *remoteAPI //exhaustruct:optional
	workloadAPI *remoteAPI //exhaustruct:optional
	afAPI       *remoteAPI
}

// moduleSet defines the migrations and wiring for the modules compiled into the server.
type moduleSet struct {
	migrations []fs.FS
	register   func(moduleDeps) (moduleHooks, error)
}

func defaultModules() moduleSet {
	return moduleSet{
		migrations: []fs.FS{
			auditserver.Migrations(),
			identityserver.Migrations(),
			projectsserver.Migrations(),
			secretsserver.Migrations(),
			modelsserver.Migrations(),
			workloadsserver.Migrations(),
			forgeserver.Migrations(),
			agentsserver.Migrations(),
		},
		register: registerModules,
	}
}

// registerModules builds and registers every module of afakt-server-next.
func registerModules(deps moduleDeps) (moduleHooks, error) {
	_, hooks, err := wireModules(deps)

	return hooks, err
}

// wireModules is [registerModules] that also returns the module a test calls.
func wireModules(deps moduleDeps) (*secretsserver.Module, moduleHooks, error) {
	projectsMod, err := buildProjectsAndForge(deps.db)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	auditMod, err := auditserver.New(deps.db.For("audit"), auditserver.SecretActions{
		Created: secretsactions.Created(),
		Granted: secretsactions.Granted(),
	})
	if err != nil {
		return nil, moduleHooks{}, fmt.Errorf("build audit module: %w", err)
	}

	secretsMod, err := buildSecretsModule(deps, auditMod)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	modelsMod, err := buildModelsModule(deps, secretsMod)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	err = registerAPIRoutes(deps.log, deps.apiMux, secretsMod, modelsMod)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	modelsMod.RegisterHTTP(deps.linkMux)

	hooks := moduleHooks{
		starts: []moduleStarter{
			{start: projectsMod.EnsureDefault, stop: nil},
			{start: secretsMod.Start, stop: nil},
		},
		runners:     []runnerFunc{secretsMod.Run},
		linkStreams: []string{modelsLinkRoute},
		afAPI:       nil,
	}

	err = registerGitHub(&hooks, deps)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	workloadsMod, err := registerWorkers(deps, secretsMod, modelsMod, auditMod, &hooks)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	err = registerAgents(deps, modelsMod.Facade(), agentWorkloads{workloadsMod}, &hooks)
	if err != nil {
		return nil, moduleHooks{}, err
	}

	return secretsMod, hooks, nil
}

// buildProjectsAndForge builds projects, and forge, which looks its projects up there.
// Forge has no route or subscriber to register, so only the module of projects comes back.
func buildProjectsAndForge(server *database.DB) (*projectsserver.Module, error) {
	projectsMod, err := projectsserver.New(server.For("projects"))
	if err != nil {
		return nil, fmt.Errorf("build projects module: %w", err)
	}

	_, err = forgeserver.New(forgeserver.Deps{DB: server.For("forge"), Projects: projectsMod})
	if err != nil {
		return nil, fmt.Errorf("build forge module: %w", err)
	}

	return projectsMod, nil
}

// registerWorkers wires the module of workloads, and the worker API, which needs the
// keys that secrets keeps and so comes after it.
func registerWorkers(
	deps moduleDeps,
	secretsMod *secretsserver.Module,
	modelsMod *modelsserver.Module,
	auditMod *auditserver.Module,
	hooks *moduleHooks,
) (*workloadsserver.Module, error) {
	records, err := auditMod.Logger(workloadsactions.All()...)
	if err != nil {
		return nil, fmt.Errorf("build workloads module: %w", err)
	}

	module, err := registerWorkloads(deps, secretsMod.ForWorkloads(), records, hooks)
	if err != nil {
		return nil, err
	}

	err = registerWorkerAPI(
		deps, secretsMod.ForIdentity(), module, modelsMod, auditMod, records, hooks,
	)
	if err != nil {
		return nil, err
	}

	return module, nil
}

func buildSecretsModule(
	deps moduleDeps, auditLog *auditserver.Module,
) (*secretsserver.Module, error) {
	secretsMod, err := secretsserver.New(secretsserver.Deps{
		DB:           deps.db.For("secrets"),
		DeploymentID: deps.db.DeploymentID,
		Audit:        auditLog,
		Hold:         deps.hold,
		KeyFile:      deps.secretKeyFile,
		Folder:       deps.folder,
		Home:         deps.home,
		Log:          deps.log.With("module", "secrets"),
	})
	if err != nil {
		return nil, fmt.Errorf("build secrets module: %w", err)
	}

	return secretsMod, nil
}

func buildModelsModule(
	deps moduleDeps, secretsMod *secretsserver.Module,
) (*modelsserver.Module, error) {
	gateway := modelsserver.Deps{
		DB:        deps.db.For("models"),
		Secrets:   secretsMod.ForGateway(),
		ProjectID: projects.DefaultID,
		Log:       deps.log.With("module", "models"),
	}
	if deps.models != nil {
		deps.models(&gateway)
	}

	modelsMod, err := modelsserver.New(gateway)
	if err != nil {
		return nil, fmt.Errorf("build models module: %w", err)
	}

	return modelsMod, nil
}

func registerGitHub(hooks *moduleHooks, deps moduleDeps) error {
	if deps.github.WebhookAddress == "" {
		return nil
	}

	module, err := githubserver.New(githubserver.Deps{
		Config:  deps.github,
		Log:     deps.log.With("module", "github"),
		Bus:     deps.bus,
		Permits: netip.Addr.IsLoopback,
	})
	if err != nil {
		return fmt.Errorf("build GitHub module: %w", err)
	}

	hooks.starts = append(hooks.starts, moduleStarter{start: module.Start, stop: module.Run})
	hooks.runners = append(hooks.runners, module.Run)

	return nil
}

func registerAPIRoutes(
	log *slog.Logger,
	mux *http.ServeMux,
	secretsMod *secretsserver.Module,
	modelsMod *modelsserver.Module,
) error {
	secretsHandler, err := secretsapi.New(secretsapi.Deps{
		Log:       log.With("api", "secrets"),
		Secrets:   secretsMod.Facade(),
		ProjectID: projects.DefaultID,
	})
	if err != nil {
		return fmt.Errorf("build secrets routes: %w", err)
	}

	modelsHandler, err := modelsapi.New(modelsapi.Deps{
		Log:       log.With("api", "models"),
		Profiles:  modelsMod.Facade(),
		ProjectID: projects.DefaultID,
	})
	if err != nil {
		return fmt.Errorf("build models routes: %w", err)
	}

	secretsHandler.RegisterHTTP(mux)
	modelsHandler.RegisterHTTP(mux)
	workflowsapi.RegisterHTTP(mux, log.With("api", "workflows"))

	return nil
}

// agentWorkloads is what agents needs of the module of workloads.
type agentWorkloads struct{ *workloadsserver.Module }

// CreateWorkload stores input, and creates a workload whose main process reads it on
// its standard input. A second call with the same request and input recovers the first
// workload, and nothing refers to the second copy of the input, so a sweep deletes it.
func (a agentWorkloads) CreateWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest, input []byte,
) (workloads.WorkloadRecord, error) {
	sum := sha256.Sum256(input)

	stored, err := a.StoreInput(
		ctx, int64(len(input)), "sha256:"+hex.EncodeToString(sum[:]), bytes.NewReader(input),
	)
	if err != nil {
		return workloads.WorkloadRecord{}, fmt.Errorf("store the workload's input: %w", err)
	}

	request.Spec.Containers = slices.Clone(request.Spec.Containers)
	request.Spec.Containers[0].StdinContent = &stored

	// A launch has no place to say that isolation is weaker.
	record, _, err := a.Module.CreateWorkload(ctx, request)
	if err != nil {
		return record, fmt.Errorf("create the launch's workload: %w", err)
	}

	return record, nil
}

// registerAgents wires the module of agents: its routes on the API's socket, and its
// workflow on the server's worker.
func registerAgents(
	deps moduleDeps, profiles models.ProfileManager, work agentWorkloads, hooks *moduleHooks,
) error {
	log := deps.log.With("module", "agents")

	module, err := agentsserver.New(agentsserver.Deps{
		DB: deps.db.For("agents"), Temporal: deps.temporal, TaskQueue: serverQueue,
		Profiles: profiles, Workloads: work, ProjectID: projects.DefaultID, Log: log,
		Telemetry: deps.telemetry,
	})
	if err != nil {
		return fmt.Errorf("build agents module: %w", err)
	}

	handler, err := agentsapi.New(agentsapi.Deps{Log: log, Launches: module})
	if err != nil {
		return fmt.Errorf("build agents routes: %w", err)
	}

	handler.RegisterHTTP(deps.apiMux)
	module.RegisterTemporal(deps.registry)

	if hooks.apiLimits == nil {
		hooks.apiLimits = make(map[string]int64)
	}

	hooks.apiLimits[agentsapi.SubmitRoute] = agentsapi.MaxLaunch
	hooks.runners = append(hooks.runners, module.Run)

	return mountAFWorkloadRoutes(hooks.afAPI, deps.apiMux, hooks.apiLimits)
}

// program holds the shared bus, muxes, health checks, and background runners built
// by modules.go.
type program struct {
	bus         nats.Bus
	apiMux      *http.ServeMux
	linkMux     *http.ServeMux
	checks      *health.Checklist
	starts      []moduleStarter
	modules     []runnerFunc
	linkStreams []string
	apiLimits   map[string]int64
	workerAPI   *remoteAPI // Nil without the origins.
	workloadAPI *remoteAPI
	afAPI       *remoteAPI // Nil without the af origin.
	// record records the requests of the listeners.
	record *telemetry.HTTP //exhaustruct:optional
}

func build(
	log *slog.Logger, cfg serverConfig, version string, providers *telemetry.Providers,
	conn connections, mods moduleSet,
) (*program, error) {
	// The data folder lock keeps a second server off this NATS store directory.
	bus, err := nats.Start(filepath.Join(cfg.dataDir, natsDirName))
	if err != nil {
		return nil, fmt.Errorf("start event bus: %w", err)
	}

	apiMux := http.NewServeMux()
	linkMux := http.NewServeMux()
	checks := new(health.Checklist)

	checks.Ready("database", conn.db.Connected)
	checks.Ready("nats", bus.Connected)

	home, _ := os.UserHomeDir() // The server also works without one.

	var hooks moduleHooks
	if mods.register != nil {
		hooks, err = mods.register(moduleDeps{
			log:           log,
			db:            conn.db,
			hold:          conn.hold,
			bus:           bus,
			temporal:      conn.workflows.temporal.Client,
			registry:      conn.workflows.worker,
			apiMux:        apiMux,
			linkMux:       linkMux,
			health:        checks,
			secretKeyFile: cfg.secretKeyFile,
			github:        cfg.github,
			folder:        cfg.dataDir,
			home:          home,
			version:       version,
			telemetry:     providers,
			server:        cfg.server,
			now:           time.Now,
			vouchClock:    time.Now,
			standIn:       nil,
		})
		if err != nil {
			bus.Stop()

			return nil, fmt.Errorf("register modules: %w", err)
		}
	}

	return &program{
		bus:         bus,
		apiMux:      apiMux,
		linkMux:     linkMux,
		checks:      checks,
		starts:      hooks.starts,
		modules:     hooks.runners,
		linkStreams: hooks.linkStreams,
		apiLimits:   hooks.apiLimits,
		workerAPI:   hooks.workerAPI,
		workloadAPI: hooks.workloadAPI,
		afAPI:       hooks.afAPI,
	}, nil
}
