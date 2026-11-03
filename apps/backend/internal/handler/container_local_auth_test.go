package handler

import (
	"context"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	pb "github.com/paasdeploy/backend/gen/go/flowdeploy/v1"
	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/requestctx"
	"github.com/paasdeploy/shared/pkg/docker"
)

type stubAgentListContainers struct {
	host       string
	containers []*pb.ContainerInfo
	err        error
	called     bool
}

func (s *stubAgentListContainers) ListContainers(_ context.Context, host string, _ int, _ bool, _ string) ([]*pb.ContainerInfo, error) {
	s.called = true
	s.host = host
	if s.err != nil {
		return nil, s.err
	}
	return s.containers, nil
}

func TestCreateContainer_MemberForbiddenOnLocalHost(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewContainerHandler(ContainerHandlerConfig{Logger: logger})

	app := fiber.New()
	app.Post("/containers", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-1", Role: domain.RoleMember})
		return h.CreateContainer(c)
	})

	body := []byte(`{"image":"alpine:latest"}`)
	req := httptest.NewRequest(http.MethodPost, "/containers", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestCreateContainer_RejectsRemoteServerID(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewContainerHandler(ContainerHandlerConfig{Logger: logger})

	app := fiber.New()
	app.Post("/containers", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "admin-1", Role: domain.RoleAdmin})
		return h.CreateContainer(c)
	})

	body := []byte(`{"image":"alpine:latest"}`)
	req := httptest.NewRequest(http.MethodPost, "/containers?serverId=srv-1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsupported remote create, got %d", resp.StatusCode)
	}
}

func TestCreateContainer_MemberRejectedWithServerID(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewContainerHandler(ContainerHandlerConfig{Logger: logger})

	app := fiber.New()
	app.Post("/containers", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-1", Role: domain.RoleMember})
		return h.CreateContainer(c)
	})

	body := []byte(`{"image":"alpine:latest"}`)
	req := httptest.NewRequest(http.MethodPost, "/containers?serverId=srv-1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsupported remote create, got %d", resp.StatusCode)
	}
}

func TestGetContainer_MemberForbiddenOnLocalHost(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewContainerHandler(ContainerHandlerConfig{Logger: logger})

	app := fiber.New()
	app.Get("/containers/:id", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-1", Role: domain.RoleMember})
		return h.GetContainer(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/containers/abc123", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestGetContainer_RemoteResolvesOwnedServer(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	serverID := "srv-1"
	ownedApp := &domain.App{
		ID:       "app-1",
		UserID:   "user-1",
		Name:     "api",
		ServerID: &serverID,
	}
	stub := &stubAgentListContainers{
		containers: []*pb.ContainerInfo{
			{
				Id:    "cid-1",
				Name:  "api",
				Image: "img:v1",
				State: "running",
				Labels: map[string]string{
					docker.LabelPaasDeployApp: "api",
				},
			},
		},
	}
	h := NewContainerHandler(ContainerHandlerConfig{
		AppRepo: ownershipAppRepo{byName: map[string]*domain.App{
			"api": ownedApp,
		}},
		ServerRepo: logsServerRepo{host: "10.0.0.5"},
		AgentPort:  50052,
		Logger:     logger,
	})
	h.remoteLister = stub

	app := fiber.New()
	app.Get("/containers/:id", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-1", Role: domain.RoleMember})
		return h.GetContainer(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/containers/cid-1?serverId=srv-1", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if !stub.called {
		t.Fatal("expected remote list call")
	}

	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !envelope.Success || envelope.Data.ID != "cid-1" {
		t.Fatalf("unexpected body: %+v", envelope)
	}
}

func TestGetContainer_RemoteRejectsForeignServer(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewContainerHandler(ContainerHandlerConfig{
		ServerRepo: logsServerRepo{},
		AgentPort:  50052,
		Logger:     logger,
	})

	app := fiber.New()
	app.Get("/containers/:id", func(c *fiber.Ctx) error {
		requestctx.SetUserInContext(c, &domain.User{ID: "user-1", Role: domain.RoleMember})
		return h.GetContainer(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/containers/cid-1?serverId=srv-other", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		t.Fatal("foreign server must not return container details")
	}
}
