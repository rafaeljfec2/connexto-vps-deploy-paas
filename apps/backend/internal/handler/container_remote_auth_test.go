package handler

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/requestctx"
	"github.com/paasdeploy/backend/internal/response"
)

type remoteOwnershipFixture struct {
	serverID string
	userA    *domain.User
	userB    *domain.User
	appA     *domain.App
	appB     *domain.App
}

func newRemoteOwnershipFixture() *remoteOwnershipFixture {
	serverID := "srv-1"
	return &remoteOwnershipFixture{
		serverID: serverID,
		userA:    &domain.User{ID: "user-a", Role: domain.RoleMember},
		userB:    &domain.User{ID: "user-b", Role: domain.RoleMember},
		appA: &domain.App{
			ID:       "app-a",
			UserID:   "user-a",
			Name:     "api-a",
			ServerID: &serverID,
		},
		appB: &domain.App{
			ID:       "app-b",
			UserID:   "user-b",
			Name:     "api-b",
			ServerID: &serverID,
		},
	}
}

type ownershipAppRepo struct {
	byName map[string]*domain.App
}

func (r ownershipAppRepo) FindAll() ([]domain.App, error)                            { return nil, nil }
func (r ownershipAppRepo) FindAllByUserID(string) ([]domain.App, error)              { return nil, nil }
func (r ownershipAppRepo) FindByRepoURL(string) (*domain.App, error)                  { return nil, domain.ErrNotFound }
func (r ownershipAppRepo) FindAllByRepoURL(string) ([]domain.App, error)             { return nil, nil }
func (r ownershipAppRepo) FindByServerID(string) ([]domain.App, error)               { return nil, nil }
func (r ownershipAppRepo) Create(domain.CreateAppInput) (*domain.App, error)         { return nil, nil }
func (r ownershipAppRepo) Update(string, domain.UpdateAppInput) (*domain.App, error) { return nil, nil }
func (r ownershipAppRepo) Delete(string) error                                         { return nil }
func (r ownershipAppRepo) HardDelete(string) error                                     { return nil }
func (r ownershipAppRepo) UpdateLastDeployedAt(string, time.Time) error { return nil }
func (r ownershipAppRepo) FindByID(string) (*domain.App, error)                   { return nil, domain.ErrNotFound }
func (r ownershipAppRepo) FindByIDAndUserID(string, string) (*domain.App, error) { return nil, domain.ErrNotFound }

func (r ownershipAppRepo) FindByName(name string) (*domain.App, error) {
	app, ok := r.byName[name]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return app, nil
}

func (f *remoteOwnershipFixture) appRepo() ownershipAppRepo {
	return ownershipAppRepo{byName: map[string]*domain.App{
		f.appA.Name: f.appA,
		f.appB.Name: f.appB,
	}}
}

func (f *remoteOwnershipFixture) handlerWithAgent() (*ContainerHandler, *recordingRemoteAgent) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	agent := newRecordingRemoteAgent(defaultOwnershipContainers())
	h := NewContainerHandler(ContainerHandlerConfig{
		AppRepo:    f.appRepo(),
		ServerRepo: logsServerRepo{host: "10.0.0.8"},
		AgentPort:  50052,
		Logger:     logger,
	})
	h.remoteLister = agent
	h.remoteMutator = agent
	return h, agent
}

func (f *remoteOwnershipFixture) mountRemoteLifecycle(app *fiber.App, h *ContainerHandler, user *domain.User) {
	app.Post("/containers/:id/start", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, user)
		return h.StartContainer(c)
	})
	app.Post("/containers/:id/stop", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, user)
		return h.StopContainer(c)
	})
	app.Delete("/containers/:id", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, user)
		return h.RemoveContainer(c)
	})
	app.Post("/containers/:id/healthcheck", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, user)
		return h.RunContainerHealthcheck(c)
	})
	app.Get("/containers/:id", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, user)
		return h.GetContainer(c)
	})
	app.Get("/containers/:id/logs", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, user)
		return h.GetContainerLogs(c)
	})
}

func TestRemoteContainerOwnership_DenyCases(t *testing.T) {
	fix := newRemoteOwnershipFixture()
	h, agent := fix.handlerWithAgent()
	app := handlerTestFiberApp()
	fix.mountRemoteLifecycle(app, h, fix.userA)

	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"start foreign", http.MethodPost, "/containers/cid-foreign/start?serverId=" + fix.serverID},
		{"stop foreign", http.MethodPost, "/containers/cid-foreign/stop?serverId=" + fix.serverID},
		{"remove foreign", http.MethodDelete, "/containers/cid-foreign?serverId=" + fix.serverID},
		{"healthcheck foreign", http.MethodPost, "/containers/cid-foreign/healthcheck?serverId=" + fix.serverID},
		{"get foreign", http.MethodGet, "/containers/cid-foreign?serverId=" + fix.serverID},
		{"logs foreign", http.MethodGet, "/containers/cid-foreign/logs?serverId=" + fix.serverID},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeMutations := agent.mutatingCalls()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			resp, err := app.Test(req, -1)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			assertHTTPErrorEnvelope(t, resp, fiber.StatusNotFound, response.ErrCodeNotFound)
			if got := agent.mutatingCalls() - beforeMutations; got != 0 {
				t.Fatalf("expected zero mutating agent calls, got %d (start=%d stop=%d remove=%d hc=%d exec=%d)",
					got, agent.StartContainerCalls, agent.StopContainerCalls, agent.RemoveContainerCalls,
				 agent.RunContainerHealthcheckCalls, agent.ExecContainerCalls)
			}
		})
	}
}

func TestRemoteContainerOwnership_AllowMutationsForOwnedContainer(t *testing.T) {
	fix := newRemoteOwnershipFixture()
	h, agent := fix.handlerWithAgent()
	app := handlerTestFiberApp()
	fix.mountRemoteLifecycle(app, h, fix.userA)

	t.Run("stop owned", func(t *testing.T) {
		agent.StopContainerCalls = 0
		req := httptest.NewRequest(http.MethodPost, "/containers/cid-owned/stop?serverId="+fix.serverID, nil)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		assertHTTPSuccessEnvelope(t, resp)
		if agent.StopContainerCalls != 1 {
			t.Fatalf("expected one StopContainer call, got %d", agent.StopContainerCalls)
		}
	})

	t.Run("remove owned", func(t *testing.T) {
		agent.RemoveContainerCalls = 0
		req := httptest.NewRequest(http.MethodDelete, "/containers/cid-owned?serverId="+fix.serverID, nil)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != fiber.StatusNoContent {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("expected 204, got %d body=%q", resp.StatusCode, string(body))
		}
		if agent.RemoveContainerCalls != 1 {
			t.Fatalf("expected one RemoveContainer call, got %d", agent.RemoveContainerCalls)
		}
	})

	t.Run("healthcheck owned", func(t *testing.T) {
		agent.RunContainerHealthcheckCalls = 0
		req := httptest.NewRequest(http.MethodPost, "/containers/cid-owned/healthcheck?serverId="+fix.serverID, nil)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		assertHTTPSuccessEnvelope(t, resp)
		if agent.RunContainerHealthcheckCalls != 1 {
			t.Fatalf("expected one healthcheck call, got %d", agent.RunContainerHealthcheckCalls)
		}
	})

	t.Run("start owned", func(t *testing.T) {
		agent.StartContainerCalls = 0
		req := httptest.NewRequest(http.MethodPost, "/containers/cid-owned/start?serverId="+fix.serverID, nil)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		assertHTTPSuccessEnvelope(t, resp)
		if agent.StartContainerCalls != 1 {
			t.Fatalf("expected one StartContainer call, got %d", agent.StartContainerCalls)
		}
	})
}

func TestExecRemoteConsole_ForeignContainerDenied(t *testing.T) {
	fix := newRemoteOwnershipFixture()
	agent := newRecordingRemoteAgent(defaultOwnershipContainers())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	execH := NewContainerExecHandler(ContainerExecHandlerConfig{
		ServerRepo: logsServerRepo{host: "10.0.0.8"},
		AppRepo:    fix.appRepo(),
		AgentPort:  50052,
		Logger:     logger,
	})
	execH.remoteAgent = agent

	_, _, err := execH.containerAuthHelper().resolveRemoteManagedContainer(context.Background(), fix.userA, "cid-foreign", fix.serverID)
	if err == nil {
		t.Fatal("expected authorization failure for foreign container")
	}
	if agent.ExecContainerCalls != 0 {
		t.Fatalf("ExecContainer must not run, calls=%d", agent.ExecContainerCalls)
	}
}
