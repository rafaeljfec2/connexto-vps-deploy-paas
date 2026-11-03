package handler

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	pb "github.com/paasdeploy/backend/gen/go/flowdeploy/v1"
	"github.com/paasdeploy/backend/internal/agentclient"
	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/middleware"
	"github.com/paasdeploy/backend/internal/response"
	"github.com/paasdeploy/backend/internal/service"
	"github.com/paasdeploy/shared/pkg/docker"
)

const (
	msgFailedStartContainer   = "Failed to start container"
	msgFailedStopContainer    = "Failed to stop container"
	msgFailedRestartContainer = "Failed to restart container"
	msgFailedRemoveContainer  = "Failed to remove container"
)

func isSelfContainerError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "cannot restart FlowDeploy backend") ||
		strings.Contains(msg, "cannot stop FlowDeploy backend")
}

type remoteContainerLogs interface {
	GetContainerLogs(ctx context.Context, host string, port int, containerID string, tail int, follow bool, since *time.Time, onLog agentclient.ContainerLogHandler) error
}

type remoteContainerLister interface {
	ListContainers(ctx context.Context, host string, port int, all bool, appID string) ([]*pb.ContainerInfo, error)
}

// remoteContainerMutator is an optional test/production seam for Agent RPCs that
// mutate or run healthchecks. When nil, ContainerHandler uses agentClient.
type remoteContainerMutator interface {
	StartContainer(ctx context.Context, host string, port int, containerID string) error
	StopContainer(ctx context.Context, host string, port int, containerID string) error
	RemoveContainer(ctx context.Context, host string, port int, containerID string, force bool) error
	RunContainerHealthcheck(ctx context.Context, host string, port int, containerID string) (*pb.RunContainerHealthcheckResponse, error)
}

type ContainerHandler struct {
	docker       *docker.Client
	agentClient  *agentclient.AgentClient
	remoteLogs   remoteContainerLogs
	remoteLister remoteContainerLister
	remoteMutator remoteContainerMutator
	serverRepo   domain.ServerRepository
	appRepo      domain.AppRepository
	appService   *service.AppService
	auditService *service.AuditService
	agentPort    int
	logger       *slog.Logger
	sseHandler   *SSEHandler
}

type ContainerHandlerConfig struct {
	Docker       *docker.Client
	AgentClient  *agentclient.AgentClient
	ServerRepo   domain.ServerRepository
	AppRepo      domain.AppRepository
	AppService   *service.AppService
	AuditService *service.AuditService
	AgentPort    int
	Logger       *slog.Logger
	SSEHandler   *SSEHandler
}

func NewContainerHandler(cfg ContainerHandlerConfig) *ContainerHandler {
	return &ContainerHandler{
		docker:       cfg.Docker,
		agentClient:  cfg.AgentClient,
		remoteLogs:   cfg.AgentClient,
		serverRepo:   cfg.ServerRepo,
		appRepo:      cfg.AppRepo,
		appService:   cfg.AppService,
		auditService: cfg.AuditService,
		agentPort:    cfg.AgentPort,
		logger:       cfg.Logger,
		sseHandler:   cfg.SSEHandler,
	}
}

func (h *ContainerHandler) invalidateContainers() {
	if h.sseHandler != nil {
		h.sseHandler.EmitInvalidate("containers")
	}
}

func (h *ContainerHandler) resolveServerHost(serverID, userID string) (string, error) {
	server, err := h.serverRepo.FindByIDForUser(serverID, userID)
	if err != nil {
		return "", fmt.Errorf("server not found: %w", err)
	}
	return server.Host, nil
}

func (h *ContainerHandler) listRemoteContainersFromAgent(ctx context.Context, host string, all bool, appID string) ([]*pb.ContainerInfo, error) {
	if h.remoteLister != nil {
		return h.remoteLister.ListContainers(ctx, host, h.agentPort, all, appID)
	}
	if h.agentClient == nil {
		return nil, fmt.Errorf("agent client not configured")
	}
	return h.agentClient.ListContainers(ctx, host, h.agentPort, all, appID)
}

func (h *ContainerHandler) remoteMutatorOrClient() remoteContainerMutator {
	if h.remoteMutator != nil {
		return h.remoteMutator
	}
	return h.agentClient
}

func (h *ContainerHandler) remoteStartContainer(ctx context.Context, host, containerID string) error {
	m := h.remoteMutatorOrClient()
	if m == nil {
		return fmt.Errorf("agent client not configured")
	}
	return m.StartContainer(ctx, host, h.agentPort, containerID)
}

func (h *ContainerHandler) remoteStopContainer(ctx context.Context, host, containerID string) error {
	m := h.remoteMutatorOrClient()
	if m == nil {
		return fmt.Errorf("agent client not configured")
	}
	return m.StopContainer(ctx, host, h.agentPort, containerID)
}

func (h *ContainerHandler) remoteRemoveContainer(ctx context.Context, host, containerID string, force bool) error {
	m := h.remoteMutatorOrClient()
	if m == nil {
		return fmt.Errorf("agent client not configured")
	}
	return m.RemoveContainer(ctx, host, h.agentPort, containerID, force)
}

func (h *ContainerHandler) remoteRunContainerHealthcheck(ctx context.Context, host, containerID string) (*pb.RunContainerHealthcheckResponse, error) {
	m := h.remoteMutatorOrClient()
	if m == nil {
		return nil, fmt.Errorf("agent client not configured")
	}
	return m.RunContainerHealthcheck(ctx, host, h.agentPort, containerID)
}

func (h *ContainerHandler) Register(app fiber.Router) {
	v1 := app.Group(APIPrefix)
	v1.Get("/containers", h.ListContainers)
	v1.Get("/containers/:id", h.GetContainer)
	v1.Post("/containers", middleware.RequireScope(domain.ScopeContainersWrite), h.CreateContainer)
	v1.Post("/containers/:id/start", middleware.RequireScope(domain.ScopeContainersWrite), h.StartContainer)
	v1.Post("/containers/:id/stop", middleware.RequireScope(domain.ScopeContainersWrite), h.StopContainer)
	v1.Post("/containers/:id/restart", middleware.RequireScope(domain.ScopeDeploy), h.RestartContainer)
	v1.Delete("/containers/:id",
		middleware.RequireScope(domain.ScopeDestructive),
		middleware.AuditDestructive(domain.EventContainerRemoved, domain.ResourceContainer, "id"),
		h.RemoveContainer,
	)
	v1.Get("/containers/:id/logs", h.GetContainerLogs)
	v1.Post("/containers/:id/healthcheck", middleware.RequireScope(domain.ScopeContainersWrite), h.RunContainerHealthcheck)
}

type ContainerResponse struct {
	ID                  string                   `json:"id"`
	Name                string                   `json:"name"`
	Image               string                   `json:"image"`
	State               string                   `json:"state"`
	Status              string                   `json:"status"`
	Health              string                   `json:"health"`
	Created             string                   `json:"created"`
	IPAddress           string                   `json:"ipAddress"`
	Ports               []ContainerPortResponse  `json:"ports"`
	Labels              map[string]string        `json:"labels"`
	Networks            []string                 `json:"networks"`
	Mounts              []ContainerMountResponse `json:"mounts"`
	IsFlowDeployManaged bool                     `json:"isFlowDeployManaged"`
}

type ContainerMountResponse struct {
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"readOnly"`
}

type ContainerPortResponse struct {
	PrivatePort int    `json:"privatePort"`
	PublicPort  int    `json:"publicPort,omitempty"`
	Type        string `json:"type"`
}

func (h *ContainerHandler) ListContainers(c *fiber.Ctx) error {
	all := c.Query("all", "true") == "true"
	serverID := c.Query("serverId", "")

	if err := RequireAdminForLocal(c, serverID); err != nil {
		return err
	}

	if serverID != "" {
		return h.listRemoteContainers(c, serverID, all)
	}

	containers, err := h.docker.ListContainers(c.Context(), all)
	if err != nil {
		h.logger.Error("Failed to list containers", "error", err)
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to list containers")
	}

	result := make([]ContainerResponse, len(containers))
	for i, container := range containers {
		result[i] = h.toContainerResponse(container)
	}

	return response.OK(c, result)
}

func (h *ContainerHandler) listRemoteContainers(c *fiber.Ctx, serverID string, all bool) error {
	host, err := h.resolveServerHost(serverID, GetUserFromContext(c).ID)
	if err != nil {
		h.logger.Error("Failed to resolve server", "serverId", serverID, "error", err)
		return response.ServerError(c, fiber.StatusInternalServerError, MsgServerNotFound)
	}

	containers, err := h.listRemoteContainersFromAgent(c.Context(), host, all, "")
	if err != nil {
		h.logger.Error("Failed to list remote containers", "serverId", serverID, "error", err)
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to list containers from remote server")
	}

	user := GetUserFromContext(c)

	result := make([]ContainerResponse, 0, len(containers))
	for _, ct := range containers {
		labels := ct.Labels
		if labels == nil {
			labels = map[string]string{}
		}

		if user != nil && !user.IsAdmin() {
			appName := labels[docker.LabelPaasDeployApp]
			if _, err := h.resolveOwnedAppFromLabel(user, appName, serverID); err != nil {
				continue
			}
		}

		ports := make([]ContainerPortResponse, 0, len(ct.Ports))
		for _, p := range ct.Ports {
			ports = append(ports, ContainerPortResponse{
				PrivatePort: int(p.ContainerPort),
				PublicPort:  int(p.HostPort),
				Type:        p.Protocol,
			})
		}

		isManaged := false
		if _, ok := labels[docker.LabelPaasDeployApp]; ok {
			isManaged = true
		}

		networks := ct.Networks
		if networks == nil {
			networks = []string{}
		}

		mounts := make([]ContainerMountResponse, 0, len(ct.Mounts))
		for _, m := range ct.Mounts {
			mounts = append(mounts, ContainerMountResponse{
				Type:        m.Type,
				Source:      m.Source,
				Destination: m.Destination,
				ReadOnly:    m.ReadOnly,
			})
		}

		result = append(result, ContainerResponse{
			ID:                  ct.Id,
			Name:                ct.Name,
			Image:               ct.Image,
			State:               ct.State,
			Status:              ct.Status,
			Ports:               ports,
			Labels:              labels,
			Networks:            networks,
			Mounts:              mounts,
			IsFlowDeployManaged: isManaged,
		})
	}

	return response.OK(c, result)
}

func (h *ContainerHandler) GetContainer(c *fiber.Ctx) error {
	id := c.Params("id")
	serverID := c.Query("serverId", "")

	if err := RequireAdminForLocal(c, serverID); err != nil {
		return err
	}

	if serverID != "" {
		return h.getRemoteContainer(c, serverID, id)
	}

	container, err := h.docker.GetContainerDetails(c.Context(), id)
	if err != nil {
		h.logger.Error("Failed to get container", "id", id, "error", err)
		return response.NotFound(c, "Container not found")
	}

	return response.OK(c, h.toContainerResponse(*container))
}

func (h *ContainerHandler) getRemoteContainer(c *fiber.Ctx, serverID, containerID string) error {
	user := GetUserFromContext(c)
	ct, _, err := h.resolveRemoteManagedContainer(c.Context(), user, containerID, serverID)
	if err != nil {
		return respondRemoteContainerAuthError(c, err)
	}
		ports := make([]ContainerPortResponse, 0, len(ct.Ports))
		for _, p := range ct.Ports {
			ports = append(ports, ContainerPortResponse{
				PrivatePort: int(p.ContainerPort),
				PublicPort:  int(p.HostPort),
				Type:        p.Protocol,
			})
		}
		labels := ct.Labels
		if labels == nil {
			labels = map[string]string{}
		}
		networks := ct.Networks
		if networks == nil {
			networks = []string{}
		}
		mounts := make([]ContainerMountResponse, 0, len(ct.Mounts))
		for _, m := range ct.Mounts {
			mounts = append(mounts, ContainerMountResponse{
				Type:        m.Type,
				Source:      m.Source,
				Destination: m.Destination,
				ReadOnly:    m.ReadOnly,
			})
		}
		isManaged := false
		if _, ok := labels[docker.LabelPaasDeployApp]; ok {
			isManaged = true
		}
		return response.OK(c, ContainerResponse{
			ID:                  ct.Id,
			Name:                ct.Name,
			Image:               ct.Image,
			State:               ct.State,
			Status:              ct.Status,
			Ports:               ports,
			Labels:              labels,
			Networks:            networks,
			Mounts:              mounts,
			IsFlowDeployManaged: isManaged,
		})
}

func (h *ContainerHandler) toContainerResponse(container docker.ContainerInfo) ContainerResponse {
	ports := make([]ContainerPortResponse, len(container.Ports))
	for i, p := range container.Ports {
		ports[i] = ContainerPortResponse{
			PrivatePort: p.PrivatePort,
			PublicPort:  p.PublicPort,
			Type:        p.Type,
		}
	}

	mounts := make([]ContainerMountResponse, len(container.Mounts))
	for i, m := range container.Mounts {
		mounts[i] = ContainerMountResponse{
			Type:        m.Type,
			Source:      m.Source,
			Destination: m.Destination,
			ReadOnly:    m.ReadOnly,
		}
	}

	networks := container.Networks
	if networks == nil {
		networks = []string{}
	}

	isFlowDeployManaged := false
	if _, ok := container.Labels[docker.LabelPaasDeployApp]; ok {
		isFlowDeployManaged = true
	}
	if network, ok := container.Labels["traefik.docker.network"]; ok {
		if network == "paasdeploy" {
			isFlowDeployManaged = true
		}
	}
	if project, ok := container.Labels["com.docker.compose.project"]; ok {
		if project == "paasdeploy" || project == "flowdeploy" {
			isFlowDeployManaged = true
		}
	}

	return ContainerResponse{
		ID:                  container.ID,
		Name:                container.Name,
		Image:               container.Image,
		State:               container.State,
		Status:              container.Status,
		Health:              container.Health,
		Created:             container.Created,
		IPAddress:           container.IPAddress,
		Ports:               ports,
		Labels:              container.Labels,
		Networks:            networks,
		Mounts:              mounts,
		IsFlowDeployManaged: isFlowDeployManaged,
	}
}
