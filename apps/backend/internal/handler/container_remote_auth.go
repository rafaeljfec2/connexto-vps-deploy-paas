package handler

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v2"
	pb "github.com/paasdeploy/backend/gen/go/flowdeploy/v1"
	"github.com/paasdeploy/backend/internal/domain"
	"github.com/paasdeploy/shared/pkg/docker"
)

var errRemoteContainerInspectFailed = errors.New("failed to inspect remote container")

func (h *ContainerHandler) resolveRemoteManagedContainer(ctx context.Context, user *domain.User, containerID, serverID string) (*pb.ContainerInfo, *domain.App, error) {
	if user == nil {
		return nil, nil, fiber.NewError(fiber.StatusUnauthorized, MsgNotAuthenticated)
	}

	host, err := h.resolveServerHost(serverID, user.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, errRemoteContainerInspectFailed
	}

	containers, err := h.listRemoteContainersFromAgent(ctx, host, true, "")
	if err != nil {
		h.logger.Error("Failed to list remote containers for authorization", "containerId", containerID, "serverId", serverID, "error", err)
		return nil, nil, errRemoteContainerInspectFailed
	}

	var matched *pb.ContainerInfo
	for _, ct := range containers {
		if ct == nil {
			continue
		}
		if ct.Id != containerID && ct.Name != containerID {
			continue
		}
		matched = ct
		break
	}
	if matched == nil {
		return nil, nil, domain.ErrNotFound
	}

	appName := ""
	if matched.Labels != nil {
		appName = matched.Labels[docker.LabelPaasDeployApp]
	}
	app, err := h.resolveOwnedAppFromLabel(user, appName, serverID)
	if err != nil {
		return nil, nil, err
	}
	return matched, app, nil
}

func (h *ContainerHandler) authorizeRemoteContainer(c *fiber.Ctx, containerID, serverID string) error {
	return h.authorizeRemoteContainerForUser(c, GetUserFromContext(c), containerID, serverID)
}

func (h *ContainerHandler) authorizeRemoteContainerForUser(c *fiber.Ctx, user *domain.User, containerID, serverID string) error {
	_, _, err := h.resolveRemoteManagedContainer(c.Context(), user, containerID, serverID)
	if err != nil {
		return respondRemoteContainerAuthError(c, err)
	}
	return nil
}

func respondRemoteContainerAuthError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return fiber.NewError(fiber.StatusNotFound, "Container or associated app not found")
	case errors.Is(err, errRestartUnmanaged), errors.Is(err, errRestartAppMismatch):
		return fiber.NewError(fiber.StatusConflict, err.Error())
	case errors.Is(err, errRemoteContainerInspectFailed):
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to inspect remote container")
	default:
		var fe *fiber.Error
		if errors.As(err, &fe) {
			return err
		}
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to authorize remote container access")
	}
}
