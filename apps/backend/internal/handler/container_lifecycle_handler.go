package handler

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/backend/internal/middleware"
	"github.com/paasdeploy/backend/internal/response"
	"github.com/paasdeploy/backend/internal/service"
	"github.com/paasdeploy/shared/pkg/docker"
)

// Restart resolution sentinels: an existing container that is not managed by
// FlowDeploy, or one whose owning app is not deployed on the selected host,
// is a 409 conflict rather than a fallback to a Docker process restart.
var (
	errRestartUnmanaged     = errors.New("container is not managed by FlowDeploy")
	errRestartAppMismatch   = errors.New("container is not associated with the selected server")
	errRestartInspectFailed = errors.New("failed to inspect remote container")
)

type CreateContainerRequest struct {
	Name          string                 `json:"name"`
	Image         string                 `json:"image"`
	Ports         []PortMappingRequest   `json:"ports,omitempty"`
	Env           map[string]string      `json:"env,omitempty"`
	Volumes       []VolumeMappingRequest `json:"volumes,omitempty"`
	Network       string                 `json:"network,omitempty"`
	RestartPolicy string                 `json:"restartPolicy,omitempty"`
	Command       []string               `json:"command,omitempty"`
}

type PortMappingRequest struct {
	HostPort      int    `json:"hostPort"`
	ContainerPort int    `json:"containerPort"`
	Protocol      string `json:"protocol,omitempty"`
}

type VolumeMappingRequest struct {
	HostPath      string `json:"hostPath"`
	ContainerPath string `json:"containerPath"`
	ReadOnly      bool   `json:"readOnly,omitempty"`
}

func (h *ContainerHandler) CreateContainer(c *fiber.Ctx) error {
	var req CreateContainerRequest
	if err := c.BodyParser(&req); err != nil {
		return response.BadRequest(c, "Invalid request body")
	}

	if req.Image == "" {
		return response.BadRequest(c, "Image is required")
	}

	opts := docker.CreateContainerOptions{
		Name:          req.Name,
		Image:         req.Image,
		Env:           req.Env,
		Network:       req.Network,
		RestartPolicy: req.RestartPolicy,
		Command:       req.Command,
	}

	for _, p := range req.Ports {
		opts.Ports = append(opts.Ports, docker.PortMapping{
			HostPort:      p.HostPort,
			ContainerPort: p.ContainerPort,
			Protocol:      p.Protocol,
		})
	}

	for _, v := range req.Volumes {
		opts.Volumes = append(opts.Volumes, docker.VolumeMapping{
			HostPath:      v.HostPath,
			ContainerPath: v.ContainerPath,
			ReadOnly:      v.ReadOnly,
		})
	}

	containerID, err := h.docker.CreateContainer(c.Context(), opts)
	if err != nil {
		h.logger.Error("Failed to create container", "error", err)
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to create container")
	}

	container, err := h.docker.GetContainerDetails(c.Context(), containerID)
	if err != nil {
		return response.OK(c, map[string]string{"id": containerID, "message": "Container created"})
	}

	h.invalidateContainers()
	return response.Created(c, h.toContainerResponse(*container))
}

func (h *ContainerHandler) StartContainer(c *fiber.Ctx) error {
	id := c.Params("id")
	serverID := c.Query("serverId", "")

	if err := RequireAdminForLocal(c, serverID); err != nil {
		return err
	}

	if serverID != "" {
		host, err := h.resolveServerHost(serverID, GetUserFromContext(c).ID)
		if err != nil {
			return response.ServerError(c, fiber.StatusInternalServerError, MsgServerNotFound)
		}
		if err := h.agentClient.StartContainer(c.Context(), host, h.agentPort, id); err != nil {
			h.logger.Error("Failed to start remote container", "id", id, "serverId", serverID, "error", err)
			return response.ServerError(c, fiber.StatusInternalServerError, msgFailedStartContainer)
		}
		h.invalidateContainers()
		return response.OK(c, map[string]string{"message": "Container started", "id": id})
	}

	if err := h.docker.StartContainer(c.Context(), id); err != nil {
		h.logger.Error("Failed to start container", "id", id, "error", err)
		return response.ServerError(c, fiber.StatusInternalServerError, msgFailedStartContainer)
	}

	h.invalidateContainers()
	return response.OK(c, map[string]string{"message": "Container started", "id": id})
}

func (h *ContainerHandler) StopContainer(c *fiber.Ctx) error {
	id := c.Params("id")
	serverID := c.Query("serverId", "")

	if err := RequireAdminForLocal(c, serverID); err != nil {
		return err
	}

	if serverID != "" {
		host, err := h.resolveServerHost(serverID, GetUserFromContext(c).ID)
		if err != nil {
			return response.ServerError(c, fiber.StatusInternalServerError, MsgServerNotFound)
		}
		if err := h.agentClient.StopContainer(c.Context(), host, h.agentPort, id); err != nil {
			h.logger.Error("Failed to stop remote container", "id", id, "serverId", serverID, "error", err)
			return response.ServerError(c, fiber.StatusInternalServerError, msgFailedStopContainer)
		}
		h.invalidateContainers()
		return response.OK(c, map[string]string{"message": "Container stopped", "id": id})
	}

	if err := h.docker.StopContainer(c.Context(), id); err != nil {
		h.logger.Error("Failed to stop container", "id", id, "error", err)
		if isSelfContainerError(err) {
			return response.BadRequest(c, "Operation not allowed for this container")
		}
		return response.ServerError(c, fiber.StatusInternalServerError, msgFailedStopContainer)
	}

	h.invalidateContainers()
	return response.OK(c, map[string]string{"message": "Container stopped", "id": id})
}

func (h *ContainerHandler) RestartContainer(c *fiber.Ctx) error {
	id := c.Params("id")
	serverID := c.Query("serverId", "")

	if err := RequireAdminForLocal(c, serverID); err != nil {
		return err
	}

	user := GetUserFromContext(c)
	if user == nil {
		return response.Unauthorized(c, MsgNotAuthenticated)
	}

	var (
		app *domain.App
		err error
	)
	if serverID != "" {
		app, err = h.resolveRemoteRestartApp(c, user, id, serverID)
	} else {
		app, err = h.resolveLocalRestartApp(c, user, id)
	}
	if err != nil {
		return respondRestartDeployError(c, err)
	}

	return h.queueContainerRestartDeployment(c, app)
}

// resolveLocalRestartApp resolves a container on the control-plane host to
// its owning FlowDeploy app. Missing containers and apps map to
// domain.ErrNotFound; unmanaged or mismatched associations map to the restart
// conflict sentinels.
func (h *ContainerHandler) resolveLocalRestartApp(c *fiber.Ctx, user *domain.User, containerID string) (*domain.App, error) {
	container, err := h.docker.GetContainerDetails(c.Context(), containerID)
	if err != nil {
		h.logger.Error("Failed to inspect container for restart", "id", containerID, "error", err)
		return nil, domain.ErrNotFound
	}

	return h.resolveOwnedAppFromLabel(user, container.Labels[docker.LabelPaasDeployApp], "")
}

// resolveRemoteRestartApp resolves a container on a remote server to its
// owning FlowDeploy app, under the caller's server ownership.
func (h *ContainerHandler) resolveRemoteRestartApp(c *fiber.Ctx, user *domain.User, containerID, serverID string) (*domain.App, error) {
	host, err := h.resolveServerHost(serverID, user.ID)
	if err != nil {
		// A missing server (or one outside the caller's scope) is a 404; an
		// unexpected persistence failure must surface as 500 instead.
		if errors.Is(err, domain.ErrNotFound) {
			h.logger.Warn("Server not found for restart", "serverId", serverID)
			return nil, domain.ErrNotFound
		}
		h.logger.Error("Failed to resolve server for restart", "serverId", serverID, "error", err)
		return nil, errRestartInspectFailed
	}

	containers, err := h.agentClient.ListContainers(c.Context(), host, h.agentPort, true, "")
	if err != nil {
		h.logger.Error("Failed to list remote containers for restart", "id", containerID, "serverId", serverID, "error", err)
		return nil, errRestartInspectFailed
	}

	found := false
	appName := ""
	for _, ct := range containers {
		if ct == nil || ct.Id != containerID {
			continue
		}
		found = true
		if ct.Labels != nil {
			appName = ct.Labels[docker.LabelPaasDeployApp]
		}
		break
	}
	if !found {
		return nil, domain.ErrNotFound
	}

	return h.resolveOwnedAppFromLabel(user, appName, serverID)
}

// resolveOwnedAppFromLabel maps the paasdeploy.app label (which records the
// app NAME, not its ID) to exactly one app owned by the caller and deployed
// on the selected host. serverID is empty for the control-plane host. Fails
// closed on unmanaged, missing, cross-owner, and mismatched associations
// without disclosing cross-owner resources.
func (h *ContainerHandler) resolveOwnedAppFromLabel(user *domain.User, appName, serverID string) (*domain.App, error) {
	if appName == "" {
		return nil, errRestartUnmanaged
	}

	app, err := h.appRepo.FindByName(appName)
	if err != nil {
		h.logger.Warn("Restart target app not found", "appName", appName)
		return nil, domain.ErrNotFound
	}
	if app.UserID != user.ID {
		h.logger.Warn("Restart target app belongs to another user", "appName", appName)
		return nil, domain.ErrNotFound
	}
	if !containerAppMatchesServer(app, serverID) {
		h.logger.Warn("Restart target app is not deployed on the selected server", "appName", appName, "serverId", serverID)
		return nil, errRestartAppMismatch
	}
	return app, nil
}

// containerAppMatchesServer reports whether the app runs on the selected
// host: local apps carry no ServerID; remote apps must match exactly.
func containerAppMatchesServer(app *domain.App, serverID string) bool {
	if serverID == "" {
		return app.ServerID == nil || *app.ServerID == ""
	}
	return app.ServerID != nil && *app.ServerID == serverID
}

// queueContainerRestartDeployment enqueues the deployment and records the
// deploy-start audit event with the container-restart source marker. A
// pending deployment maps to the same 409 conflict as a concurrent enqueue.
func (h *ContainerHandler) queueContainerRestartDeployment(c *fiber.Ctx, app *domain.App) error {
	deployment, err := h.appService.TriggerContainerRestartDeploy(app.ID)
	if err != nil {
		h.logger.Error("Failed to queue container restart deployment", "appId", app.ID, "appName", app.Name, "error", err)
		return respondRestartDeployError(c, err)
	}

	logContainerRestartDeployStart(h.auditService, c, deployment, app)

	h.invalidateContainers()
	return response.Accepted(c, deployment)
}

// respondRestartDeployError maps restart resolution and enqueue failures to
// the API contract: 404 for missing resources, 409 for unmanaged/mismatched
// containers and pending or concurrent deployments, 500 for infrastructure
// failures.
func respondRestartDeployError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return response.NotFound(c, "Container or associated app not found")
	case errors.Is(err, errRestartUnmanaged), errors.Is(err, errRestartAppMismatch):
		return response.Conflict(c, err.Error())
	case errors.Is(err, domain.ErrDeployInProgress), errors.Is(err, domain.ErrDeploymentAlreadyActive):
		return response.Conflict(c, "deployment already in progress for this app")
	case errors.Is(err, errRestartInspectFailed):
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to inspect remote container")
	default:
		return response.ServerError(c, fiber.StatusInternalServerError, "Failed to restart container")
	}
}

// logContainerRestartDeployStart records the deploy-start audit event with
// the container-restart source marker. Best-effort: an audit write failure is
// logged but does not undo the already-enqueued deployment.
func logContainerRestartDeployStart(auditService *service.AuditService, c *fiber.Ctx, deployment *domain.Deployment, app *domain.App) {
	if auditService == nil {
		return
	}
	auditCtx := auditService.ExtractContext(c)
	auditService.Log(c.Context(), auditCtx, domain.EventDeployStarted, domain.ResourceDeployment, &deployment.ID, &app.Name, map[string]interface{}{
		"app_id":     app.ID,
		"commit_sha": deployment.CommitSHA,
		"source":     AuditSourceContainerRestart,
	})
}

func (h *ContainerHandler) RemoveContainer(c *fiber.Ctx) error {
	id := c.Params("id")
	force := c.Query("force", "false") == "true"
	serverID := c.Query("serverId", "")

	if err := RequireAdminForLocal(c, serverID); err != nil {
		return err
	}

	report := response.DryRunReport{
		Action:      "containers.remove",
		Resource:    "container",
		ResourceID:  id,
		Description: "Would remove the Docker container",
		Effects: []string{
			"the container is stopped (if running) and removed from the host",
			"associated logs/state are lost",
		},
		Reversible: false,
		Metadata: map[string]any{
			"force":    force,
			"serverId": serverID,
		},
	}
	if abort, errEnforce := middleware.EnforceDestructive(c, report); abort || errEnforce != nil {
		return errEnforce
	}

	if serverID != "" {
		host, err := h.resolveServerHost(serverID, GetUserFromContext(c).ID)
		if err != nil {
			return response.ServerError(c, fiber.StatusInternalServerError, MsgServerNotFound)
		}
		if err := h.agentClient.RemoveContainer(c.Context(), host, h.agentPort, id, force); err != nil {
			h.logger.Error("Failed to remove remote container", "id", id, "serverId", serverID, "error", err)
			return response.ServerError(c, fiber.StatusInternalServerError, msgFailedRemoveContainer)
		}
		h.invalidateContainers()
		return response.NoContent(c)
	}

	if err := h.docker.RemoveContainer(c.Context(), id, force); err != nil {
		h.logger.Error("Failed to remove container", "id", id, "error", err)
		return response.ServerError(c, fiber.StatusInternalServerError, msgFailedRemoveContainer)
	}

	h.invalidateContainers()
	return response.NoContent(c)
}
